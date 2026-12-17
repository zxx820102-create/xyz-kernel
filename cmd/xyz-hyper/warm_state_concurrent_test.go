package main

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// Exercise both replace-on-save pointers while /api/state is reading them.
// Run with -race. Only the in-process handler and a temporary data directory are used.
func TestWarmConcurrentStateAndPublish(t *testing.T) {
	h, err := newWarmHumanAppHandler(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var st struct {
		Tasks []struct {
			ID string `json:"task_id"`
		} `json:"guild_tasks"`
		Credits float64 `json:"my_credits"`
	}
	state := func() string { return warmRequest(t, h, "GET", "/api/state", "", 200) }
	if err := json.Unmarshal([]byte(state()), &st); err != nil || len(st.Tasks) == 0 {
		t.Fatalf("expected an initial guild task: %v", err)
	}
	verify, err := json.Marshal(map[string]string{"task_id": st.Tasks[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	const posts = 12
	startBalance := st.Credits
	var wg sync.WaitGroup
	start := make(chan struct{})
	run := func(n int, method, path string, body func(int) string) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for i := 0; i < n; i++ {
				req := httptest.NewRequest(method, path, strings.NewReader(body(i)))
				req.Header.Set("Content-Type", "application/json")
				rr := httptest.NewRecorder()
				h.ServeHTTP(rr, req)
				if rr.Code != 200 || !json.Valid(rr.Body.Bytes()) {
					t.Errorf("%s: %d %s", path, rr.Code, rr.Body.String())
					return
				}
			}
		}()
	}
	run(3*posts, "GET", "/api/state", func(int) string { return "" })
	run(posts, "POST", "/api/bounty/post", func(i int) string { return fmt.Sprintf(`{"title":"sample-%d","amount":1}`, i) })
	run(1, "POST", "/api/guild/verify", func(int) string { return string(verify) })
	close(start)
	wg.Wait()
	if err := json.Unmarshal([]byte(state()), &st); err != nil || st.Credits != startBalance-posts {
		t.Fatalf("final balance %v, expected %v, err %v", st.Credits, startBalance-posts, err)
	}
}
