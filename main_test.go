package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type testTransport func(*http.Request) (*http.Response, error)

func (f testTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSubmissionFlow(t *testing.T) {
	old := client
	defer func() { client = old }()
	calls := 0
	client = &http.Client{Transport: testTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		w := httptest.NewRecorder()
		switch r.URL.String() {
		case LOGIN_URL:
			if r.FormValue("uname") != "user" || r.FormValue("password") != "pass" {
				t.Error("invalid login form")
			}
		case SUBMIT_URL:
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Fatal(err)
			}
			if r.FormValue("cpid") != "123" || r.FormValue("language") != "4" {
				t.Error("invalid submission fields")
			}
			f, _, err := r.FormFile("sourcefile")
			if err != nil {
				t.Fatal(err)
			}
			data, _ := io.ReadAll(f)
			f.Close()
			if string(data) != "print(1)" {
				t.Error("invalid source")
			}
			io.WriteString(w, `<div data-sid="42"></div>`)
		case STATUS_URL:
			if r.FormValue("sid") != "42" {
				t.Error("invalid submission ID")
			}
			io.WriteString(w, `{"cd":0,"jd":"<a title='Correct'></a><a title='Wrong answer'></a>"}`)
		case PROBLEM_URL + "123":
			io.WriteString(w, `<div class="panel"><h2>Contest</h2><h2>Problem</h2></div>`)
		default:
			t.Fatalf("unexpected request: %s", r.URL)
		}
		return w.Result(), nil
	})}
	file := filepath.Join(t.TempDir(), "123.py")
	if err := os.WriteFile(file, []byte("print(1)"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := auth("user", "pass"); err != nil {
		t.Fatal(err)
	}
	response, err := submit_problem("123", 4, file)
	if err != nil {
		t.Fatal(err)
	}
	if err := show_title("123"); err != nil {
		t.Fatal(err)
	}
	if err := get_results(response); err != nil {
		t.Fatal(err)
	}
	if calls != 4 {
		t.Fatalf("got %d requests", calls)
	}
	if err := get_results("no submission"); err == nil || !strings.Contains(err.Error(), "submission ID") {
		t.Fatal("missing ID was accepted")
	}
}
