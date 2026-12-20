package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestZenProtocol(t *testing.T) {
	t.Setenv("OPENCODE_API_KEY", "fixture")
	saved := http.DefaultClient
	defer func() { http.DefaultClient = saved }()
	calls := 0
	http.DefaultClient = &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		var p M
		if json.NewDecoder(req.Body).Decode(&p) != nil || p["model"] != zenModel || p["reasoning_effort"] != "medium" || req.Header.Get("x-opencode-session") != "test-session" || req.URL.String() != zenEndpoint || req.Header.Get("Authorization") != "Bearer fixture" {
			t.Fatal("wrong OpenCode request")
		}
		name, args := "list_activities", "{}"
		if calls == 2 {
			messages := p["messages"].([]any)
			if len(messages) != 4 || messages[2].(M)["reasoning_content"] != "fixture" || !strings.Contains(messages[3].(M)["content"].(string), "529900") {
				t.Fatal("tool result missing")
			}
			name, args = "propose", `{"Aid":7}`
		}
		call := M{"id": "call", "type": "function", "function": M{"name": name, "arguments": args}}
		data, _ := json.Marshal(M{"choices": []M{{"message": M{"reasoning_content": "fixture", "tool_calls": []M{call}}}}})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(data)))}, nil
	})}
	d, _, e := callModel(context.Background(), "黑色手机", func(context.Context, activityFilter) ([]Activity, error) {
		return []Activity{{ID: 7, Price: 529900}}, nil
	}, "test-session", 1)
	if e != nil || calls != 2 || d.Aid != 7 {
		t.Fatal(d, e)
	}
}

func TestProductFilter(t *testing.T) {
	for _, raw := range []string{`{"sort":"price;DELETE"}`, `{"min_price":200,"max_price":100}`, `{"terms":[" "]}`, `{"next":true,"kind":"手机"}`, `{"from":"明天"}`, `{"limit":500}`, `{"max_price":-1}`} {
		var f productFilter
		if f.parse(raw) {
			t.Fatal(raw)
		}
	}
}
