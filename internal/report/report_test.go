package report

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/veniceai0x/endpoint-finder/internal/model"
)

func sample() model.Result {
	return model.Result{
		Target:       "https://example.com",
		PagesCrawled: 2,
		JSAnalyzed:   1,
		GeneratedAt:  "2024-01-01T00:00:00Z",
		Endpoints: []model.Endpoint{
			{
				Method: "POST",
				URL:    "https://example.com/api/login",
				Path:   "/api/login",
				Parameters: []model.Parameter{
					{Name: "token", Value: "abc", In: "form", Hidden: true},
					{Name: "user", In: "body"},
				},
				Sources: []string{"https://example.com/app.js"},
			},
		},
	}
}

func TestText(t *testing.T) {
	txt := Text(sample())
	for _, want := range []string{"POST", "/api/login", "token=abc(hidden)", "user", "Pages crawled     : 2", "Endpoints found   : 1"} {
		if !strings.Contains(txt, want) {
			t.Errorf("text report missing %q\n%s", want, txt)
		}
	}
}

func TestJSON(t *testing.T) {
	b, err := JSON(sample())
	if err != nil {
		t.Fatal(err)
	}
	var decoded model.Result
	if err := json.Unmarshal(b, &decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded.Endpoints) != 1 || decoded.Endpoints[0].Method != "POST" {
		t.Errorf("unexpected decoded result: %+v", decoded)
	}
	params := decoded.Endpoints[0].Parameters
	if len(params) != 2 || params[0].Name != "token" || !params[0].Hidden || params[0].Value != "abc" {
		t.Errorf("parameter details not preserved: %+v", params)
	}
}
