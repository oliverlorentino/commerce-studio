package application

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/oliverlorentino/commerce-studio/internal/agent"
	"github.com/oliverlorentino/commerce-studio/internal/cad"
	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

type TaskStore interface {
	Control(context.Context, string, string, int64, bool) (domain.Task, error)
	Events(context.Context, string, string, int64) ([]domain.TaskEvent, error)
	Reports(context.Context, string, int64, int) ([]domain.Task, error)
	Load(context.Context, string) (domain.Project, error)
	BeginTask(context.Context, domain.Task) (domain.Task, error)
	Task(context.Context, string, string) (domain.Task, error)
	History(context.Context, string, int64, int) ([]domain.Task, error)
	Transition(context.Context, domain.Task, domain.State, *domain.Project) error
	Interrupt(context.Context) error
}

type Queue interface {
	Accepts(domain.Request) bool
	Enqueue(context.Context, domain.Task, domain.Product, agent.Background) (domain.Task, error)
}

type Tasks struct {
	Queue   Queue
	store   TaskStore
	slots   chan struct{}
	mu      sync.Mutex
	active  map[string]context.CancelFunc
	closed  bool
	workers sync.WaitGroup
}

func NewTasks(ctx context.Context, store TaskStore, capacity int) (*Tasks, error) {
	if err := store.Interrupt(ctx); err != nil {
		return nil, err
	}
	return &Tasks{store: store, slots: make(chan struct{}, capacity), active: make(map[string]context.CancelFunc)}, nil
}

func (s *Tasks) Close() {
	s.mu.Lock()
	s.closed = true
	for _, cancel := range s.active {
		cancel()
	}
	s.mu.Unlock()
	s.workers.Wait()
}

func (s *Tasks) Acquire() (func(), error) {
	select {
	case s.slots <- struct{}{}:
		return func() { <-s.slots }, nil
	default:
		return nil, domain.ErrBusy
	}
}

func (s *Tasks) Reports(ctx context.Context, project string, before int64) ([]domain.Task, error) {
	if !domain.ID.MatchString(project) || before < 0 {
		return nil, domain.ErrInvalid
	}
	return s.store.Reports(ctx, project, before, 10)
}

func (s *Tasks) History(ctx context.Context, project string, before int64) ([]domain.Task, error) {
	if !domain.ID.MatchString(project) || before < 0 {
		return nil, domain.ErrInvalid
	}
	rows, err := s.store.History(ctx, project, before, 20)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i], err = s.withRecovery(ctx, rows[i])
		if err != nil {
			return nil, err
		}
	}
	return rows, nil
}

func (s *Tasks) Get(ctx context.Context, project, id string) (domain.Task, error) {
	t, err := s.store.Task(ctx, project, id)
	if err != nil {
		return t, err
	}
	return s.withRecovery(ctx, t)
}

// The latest in-progress brief stays in context even when the user asks
// several unrelated questions. Rows arrive newest first, scoped to one project.
func conversationHistory(rows []domain.Task, provider string, revision int64) []domain.Message {
	const limit = 4
	history := make([]domain.Message, 0, limit)
	seenBrief := false
	for _, row := range rows {
		msg := row.Result
		if row.Provider != provider || row.State == domain.Rejected || row.State == domain.Superseded || msg.Answer == "" && !msg.NoMatches {
			continue
		}
		isBrief := msg.Intake != nil || (msg.Draft != nil && msg.Draft.Brief != nil)
		if isBrief && row.Revision != revision {
			continue
		}
		if len(history) < limit {
			history = append(history, msg)
		} else if !seenBrief && msg.WorkingBrief() != nil {
			history[limit-1] = msg
		}
		seenBrief = seenBrief || isBrief
		if len(history) == limit && seenBrief {
			break
		}
	}
	slices.Reverse(history)
	return history
}

// The HTTP request owns admission only. After commit the service owns the
// execution context. A repeated request ID must never start a second model call.
func (s *Tasks) Start(ctx context.Context, project string, r domain.Request, model agent.Model) (domain.Task, error) {
	if r.AllowsSearch() {
		r.SearchLimit = r.WebBudget()
	}
	t := domain.Task{Project: project, Request: r, State: domain.Running, Result: domain.Message{Question: r.Question}}
	if err := r.Validate(); err != nil {
		return t, err
	}
	p, err := s.store.Load(ctx, project)
	if err != nil {
		return t, err
	}
	var background agent.Background
	if r.Mode == "compare" {
		source, err := s.store.Task(ctx, project, r.ReviewOf)
		if err != nil {
			return t, err
		}
		if source.Revision != r.Revision {
			return t, domain.ErrStale
		}
		retained := (source.State == domain.Done || source.State == domain.Pending || source.State == domain.Rejected) && len(source.Result.Retrieved) > 0
		if (source.State != domain.Failed && !retained) || source.Provider != r.Provider || source.Result.Research == nil || source.Stage != r.Stage {
			return t, domain.ErrInvalid
		}
		eligible := legacyEligible(*source.Result.Research)
		if len(eligible.Hits) == 0 {
			return t, domain.ErrTransition
		}
		background.Research = &eligible
	} else if !r.Local() {
		rows, err := s.store.History(ctx, project, 0, 20)
		if err != nil {
			return t, err
		}
		background.Recent = conversationHistory(rows, r.Provider, p.Revision)
		background.Reports = agent.RecentReports(rows, r.Provider, p.Revision)
		if id := p.Product.ResearchReport; id != "" {
			report, err := s.store.Task(ctx, project, id)
			if err != nil {
				return t, err
			}
			if report.Provider == r.Provider && (report.HasReport() || report.State == domain.Pending && p.Product.Direction != nil && slices.Contains(report.Result.Options, p.Product.Direction.Item)) {
				background.Report = report.Result.Answer
			}
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return t, domain.ErrBusy
	}
	// Another caller might have submitted the same ID while the snapshot
	// was loading. Only admission is serialized, never history or model IO.
	if prior, e := s.store.Task(ctx, project, r.ID); e == nil {
		if prior.Request != r {
			return t, domain.ErrTransition
		}
		return prior, nil
	} else if !errors.Is(e, domain.ErrMissing) {
		return t, e
	}
	if p.Revision != r.Revision {
		return t, domain.ErrConflict
	}
	t.Created = time.Now().UnixMilli()
	t.Updated = t.Created
	if s.Queue != nil && s.Queue.Accepts(r) {
		return s.Queue.Enqueue(ctx, t, p.Product, background)
	}
	release, err := s.Acquire()
	if err != nil {
		return t, err
	}
	t, err = s.store.BeginTask(ctx, t)
	if err != nil {
		release()
		return t, err
	}
	run, cancel := context.WithTimeout(context.Background(), 115*time.Second)
	s.active[t.ID] = cancel
	s.workers.Go(func() {
		defer func() {
			cancel()
			release()
			s.mu.Lock()
			delete(s.active, t.ID)
			s.mu.Unlock()
		}()
		s.execute(run, t, p.Product, model, background)
	})
	return t, nil
}

func (s *Tasks) execute(ctx context.Context, t domain.Task, p domain.Product, model agent.Model, background agent.Background) {
	defer func() {
		if recover() != nil {
			slog.Error("agent panic", "task", t.ID)
			t.State = domain.Failed
			t.Detail = "执行异常，未修改项目。"
			t.Result = domain.Message{Question: t.Question}
		}
		s.finish(t)
	}()
	progress := func(detail string, steps []string) error {
		t.Result.Steps = slices.Clone(steps)
		t.Detail = detail
		return s.store.Transition(ctx, t, domain.Running, nil)
	}
	msg, err := agent.Execute(ctx, model, p, t.Request, background, progress)
	t = Complete(ctx, t, msg, err)
}

func Complete(ctx context.Context, t domain.Task, msg domain.Message, err error) domain.Task {
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		t.State, t.Detail = domain.Interrupted, "服务停止，任务已中断。"
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		t.State, t.Detail = domain.Failed, "执行超时，请缩小任务范围。"
	case errors.Is(err, agent.ErrLimit), len(msg.Answer) > 128000:
		t.State, t.Detail = domain.Failed, "已达执行上限，请缩小任务范围。"
	case errors.Is(err, agent.ErrPermission):
		t.State, t.Detail = domain.Failed, "密钥无效或无模型访问权限。"
	case errors.Is(err, agent.ErrBalance):
		t.State, t.Detail = domain.Failed, "该平台 API 余额或可用额度不足，请检查账单或切换供应商。"
	case errors.Is(err, cad.ErrKernel):
		t.State, t.Detail = domain.Failed, "CAD 引擎未就绪或生成超时，请检查服务端 CadQuery 环境。"
	case errors.Is(err, agent.ErrMissingCAD):
		t.State, t.Detail = domain.Failed, "尚未生成有效的 CAD 实体，请核实所选方案的高度与零件结构。"
	case errors.Is(err, agent.ErrMissingPlan):
		t.State, t.Detail = domain.Failed, "没有生成可确认的商品方案。请补充商品目标或规格后再试。"
	case errors.Is(err, agent.ErrComparison):
		t.State, t.Detail = domain.Failed, "商品方向与来源未能核对，未生成报告。"
		if msg.Research != nil && len(msg.Sources) > 0 {
			t.Result = msg
			t.Detail = "方向对比未通过校验。已保存检索来源，可以只重做分析。"
		}
	case errors.Is(err, agent.ErrNoSources):
		t.State, t.Detail = domain.Failed, "本次搜索未返回可核对的来源，请调整商品关键词后重试。"
	case errors.Is(err, agent.ErrQuota):
		t.State, t.Detail = domain.Failed, "请求受限，请稍后再试或核对账户额度。"
	case errors.Is(err, domain.ErrInvalid):
		t.State, t.Detail = domain.Failed, "请检查项目数据和上下文长度。"
	case err != nil:
		t.State, t.Detail = domain.Failed, "执行失败，请检查密钥、网络、模型权限或额度。"
	default:
		t.State, t.Detail, t.Result = domain.Done, "", msg
		if msg.Draft != nil {
			t.State = domain.Pending
		}
	}
	return t
}

func (s *Tasks) finish(t domain.Task) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		err = s.store.Transition(ctx, t, domain.Running, nil)
		if errors.Is(err, domain.ErrTransition) {
			return
		}
		if err == nil {
			slog.Info("agent completed", "task", t.ID, "state", t.State, "mode", t.Mode, "elapsed_ms", time.Now().UnixMilli()-t.Created)
			return
		}
		if ctx.Err() != nil {
			break
		}
		time.Sleep(time.Duration(attempt+1) * 100 * time.Millisecond)
	}
	slog.Error("agent result write failed", "task", t.ID, "error", err)
}

func (s *Tasks) Cancel(ctx context.Context, project, id string) (domain.Task, error) {
	t, err := s.Get(ctx, project, id)
	if err != nil || t.State == domain.Cancelled {
		return t, err
	}
	if t.State != domain.Running {
		return t, domain.ErrTransition
	}
	t.State, t.Detail = domain.Cancelled, "已停止任务。"
	if err = s.store.Transition(ctx, t, domain.Running, nil); err != nil {
		if errors.Is(err, domain.ErrTransition) {
			if current, e := s.Get(ctx, project, id); e == nil && current.State == domain.Cancelled {
				return current, nil
			}
		}
		return t, err
	}
	s.mu.Lock()
	if cancel := s.active[id]; cancel != nil {
		cancel()
	}
	s.mu.Unlock()
	return s.Get(ctx, project, id)
}

func (s *Tasks) Decide(ctx context.Context, project, id string, decision domain.State) (domain.Project, error) {
	if decision != domain.Approved && decision != domain.Rejected {
		return domain.Project{}, domain.ErrInvalid
	}
	// Read the product first. A revision increase caused by a concurrent
	// approval then also implies its decision is already visible.
	p, err := s.store.Load(ctx, project)
	if err != nil {
		return p, err
	}
	t, err := s.Get(ctx, project, id)
	if err != nil {
		return p, err
	}
	if t.State == decision {
		return s.store.Load(ctx, project)
	}
	next, err := t.Decide(p, decision)
	if err != nil {
		return p, err
	}
	t.State = decision
	t.Result.Decision = string(decision)
	var write *domain.Project
	if decision == domain.Approved {
		next.Updated = time.Now().UnixMilli()
		write = &next
	}
	err = s.store.Transition(ctx, t, domain.Pending, write)
	if errors.Is(err, domain.ErrTransition) {
		current, e := s.Get(ctx, project, id)
		if e == nil && current.State == decision {
			return s.store.Load(ctx, project)
		}
	}
	return next, err
}

func (s *Tasks) Control(ctx context.Context, p, id string, v int64, paused bool) (domain.Task, error) {
	return s.store.Control(ctx, p, id, v, paused)
}
func (s *Tasks) Events(ctx context.Context, p, id string, after int64) ([]domain.TaskEvent, error) {
	return s.store.Events(ctx, p, id, after)
}
