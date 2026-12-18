package agent

import (
	"errors"
	"strings"
	"testing"
)

func TestResearchCitationValidation(t *testing.T) {
	c := Comparison{Recommendation: "先验证摆件", Options: []Option{{"摆件", "假设", 0, ""}, {"饰品", "假设", 0, ""}}}
	urls := []SearchHit{{URL: "https://example.com", Title: "test material"}}
	if _, _, err := c.render(urls); !errors.Is(err, ErrNoSources) {
		t.Fatal("uncited comparison", err)
	}
	c.Options[0].Evidence = "test material"
	c.Options[0].Source = 2
	if _, _, err := c.render(urls); !errors.Is(err, ErrComparison) {
		t.Fatal("unverified citation", err)
	}
	c.Options[0].Source = 1
	c.Options[1].Finding = "[伪造来源](https://invalid.example)"
	if _, _, err := c.render(urls); !errors.Is(err, ErrComparison) {
		t.Fatal("injected links", err)
	}
}

func TestComparisonWhitespaceAndMisplacedCitation(t *testing.T) {
	hits := []SearchHit{{URL: "https://example.org/necklace", Excerpt: "Pet Cremation Jewelry\nNecklace Pendant"}, {URL: "https://example.org/keychain", Title: "Dog Memorial Personalized Keychain"}}
	c := Comparison{Recommendation: " 优先验证钥匙扣。\r\n", Options: []Option{
		{Name: "吊坠\n", Finding: "\t可随身佩戴\r\n", Source: 2, Evidence: "Jewelry Necklace Pendant"},
		{Name: "钥匙扣", Finding: "可定制", Source: 2, Evidence: "Personalized Keychain"},
	}}
	answer, names, err := c.render(hits)
	if err != nil || names[0] != "吊坠" || !strings.HasSuffix(answer, "优先验证钥匙扣。") || !strings.Contains(answer, "可随身佩戴 [来源 1](<https://example.org/necklace>)") {
		t.Fatal(answer, err)
	}
	for _, bad := range []string{"", "\n ", "虚构不存在的商品", "Key"} {
		c.Options[0].Evidence = bad
		if _, _, err := c.render(hits); !errors.Is(err, ErrComparison) {
			t.Fatal("unsupported evidence", bad)
		}
	}
	c.Options[0].Evidence = "Jewelry Necklace Pendant"
	c.Recommendation = "中间\n分行"
	if _, _, err = c.render(hits); !errors.Is(err, ErrComparison) {
		t.Fatal("embedded newline accepted")
	}
	hits = append(hits, hits[0])
	if _, ok := resolveCitation(hits, 2, c.Options[0].Evidence); ok {
		t.Fatal("ambiguous source remapped")
	}
}
