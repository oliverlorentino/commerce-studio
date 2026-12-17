package ai

import (
	"errors"
	"strings"
)

const (
	DeepSeek = "deepseek"
	OpenAI   = "openai"
)

type Providers struct {
	keys    map[string]string
	Default string
}

// Only named, trusted endpoints are available. No request can override a host
// or forward a server credential to a different provider.
func NewProviders(deepseekKey, openaiKey, preferred string) (Providers, error) {
	if preferred == "" {
		preferred = DeepSeek
	}
	if preferred != OpenAI && preferred != DeepSeek {
		return Providers{}, errors.New("STUDIO_AI_PROVIDER must be deepseek or openai")
	}
	keys := map[string]string{DeepSeek: strings.TrimSpace(deepseekKey), OpenAI: strings.TrimSpace(openaiKey)}
	for _, k := range keys {
		if k != "" && !validKey(k) {
			return Providers{}, errors.New("invalid AI credential format")
		}
	}
	return Providers{keys: keys, Default: preferred}, nil
}
func validKey(s string) bool                    { return s != "" && len(s) <= 1024 && !strings.ContainsAny(s, " \t\r\n") }
func (p Providers) Configured(name string) bool { return p.keys[name] != "" }

func (p Providers) For(name, temporary string) (Client, error) {
	// Older clients sent a temporary OpenAI credential without a provider.
	if name == "" {
		if temporary != "" {
			name = OpenAI
		} else {
			name = p.Default
		}
	}
	if name != OpenAI && name != DeepSeek {
		return Client{}, errors.New("未知的模型供应商")
	}
	key := p.keys[name]
	if key == "" {
		key = strings.TrimSpace(temporary)
	}
	if !validKey(key) {
		if name == DeepSeek {
			return Client{}, errors.New("请配置有效的 DeepSeek 密钥")
		}
		return Client{}, errors.New("请配置有效的 OpenAI 密钥")
	}
	return Client{Provider: name, Key: key}, nil
}
