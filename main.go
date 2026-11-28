package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/manifoldco/promptui"
	"golang.org/x/net/html"
	"golang.org/x/term"
)

const (
	LOGIN_URL   = "https://usaco.org/current/tpcm/login-session.php"
	SUBMIT_URL  = "https://usaco.org/current/tpcm/submit-solution.php"
	STATUS_URL  = "https://usaco.org/current/tpcm/status-update.php"
	PROBLEM_URL = "https://usaco.org/index.php?page=viewproblem2&cpid="
)

var LANGUAGES = map[string]int{
	"c": 1, "cpp-11": 6, "cpp-17": 7, "java": 9, "python2": 3, "python3": 4,
}

var client = func() *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar, Timeout: 30 * time.Second}
}()

type config struct {
	Username   string `json:"uname"`
	Password   string `json:"passwd"`
	Language   string `json:"language"`
	FilenameID string `json:"fil"`
}

func get_config_dir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "usaco-cli"), nil
}

func create_config_file(dir string) error {
	var c config
	fmt.Print("Please enter Username: ")
	if _, err := fmt.Scanln(&c.Username); err != nil {
		return err
	}
	fmt.Print("Please enter password: ")
	password, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Println()
	if err != nil {
		return err
	}
	c.Password = string(password)
	langs := make([]string, 0, len(LANGUAGES))
	for lang := range LANGUAGES {
		langs = append(langs, lang)
	}
	sort.Strings(langs)
	_, c.Language, err = (&promptui.Select{Label: "Select default language", Items: langs}).Run()
	if err != nil {
		return err
	}
	_, c.FilenameID, err = (&promptui.Select{Label: "Does filename = problem id", Items: []string{"Yes", "No"}}).Run()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	path := filepath.Join(dir, "creds.json")
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err = f.Chmod(0600); err != nil {
		return err
	}
	if err = f.Truncate(0); err != nil {
		return err
	}
	_, err = f.Write(data)
	return err
}

func responseBody(resp *http.Response, err error) ([]byte, error) {
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	return body, nil
}

func auth(uname, passwd string) error {
	_, err := responseBody(client.PostForm(LOGIN_URL, url.Values{"uname": {uname}, "password": {passwd}, "login": {"Login"}}))
	return err
}

func submit_problem(cpid string, lang int, filename string) (string, error) {
	f, err := os.Open(filename)
	if err != nil {
		return "", err
	}
	defer f.Close()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for key, value := range map[string]string{"cpid": cpid, "language": strconv.Itoa(lang), "solution-submit": "Submit Solution"} {
		if err := w.WriteField(key, value); err != nil {
			return "", err
		}
	}
	part, err := w.CreateFormFile("sourcefile", filepath.Base(filename))
	if err != nil {
		return "", err
	}
	if _, err = io.Copy(part, f); err != nil {
		return "", err
	}
	if err = w.Close(); err != nil {
		return "", err
	}
	req, err := http.NewRequest(http.MethodPost, SUBMIT_URL, &body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Referer", PROBLEM_URL+url.QueryEscape(cpid))
	req.Header.Set("Origin", "https://usaco.org")
	data, err := responseBody(client.Do(req))
	return string(data), err
}

var submissionID = regexp.MustCompile(`data-sid=["'](\d+)["']`)

func get_results(text string) error {
	match := submissionID.FindStringSubmatch(text)
	if match == nil {
		return errors.New("could not find submission ID in response; check credentials and problem ID")
	}
	for {
		body, err := responseBody(client.PostForm(STATUS_URL, url.Values{"sid": {match[1]}}))
		if err != nil {
			return err
		}
		var result struct {
			Code    *int   `json:"cd"`
			Status  string `json:"sc"`
			Summary string `json:"sr"`
			Output  string `json:"output"`
			Details string `json:"jd"`
		}
		if err := json.Unmarshal(body, &result); err != nil {
			return fmt.Errorf("invalid status response: %w", err)
		}
		if result.Code == nil {
			return errors.New("status response missing cd")
		}
		if *result.Code < 0 {
			time.Sleep(3 * time.Second)
			continue
		}
		if result.Status == "status-no" {
			fmt.Println(result.Summary)
			lines := strings.Split(strings.TrimSpace(result.Output), "\n")
			if len(lines) > 15 {
				lines = lines[:15]
				defer fmt.Println("Output truncated to first 15 lines")
			}
			fmt.Println(strings.Join(lines, "\n"))
			return nil
		}
		doc, err := html.Parse(strings.NewReader(result.Details))
		if err != nil {
			return err
		}
		correct, total := 0, 0
		var walk func(*html.Node)
		walk = func(n *html.Node) {
			if n.Type == html.ElementNode && n.Data == "a" {
				for _, attr := range n.Attr {
					if attr.Key == "title" {
						total++
						color := "\033[31m"
						if strings.Contains(strings.ToLower(attr.Val), "correct") {
							correct++
							color = "\033[32m"
						}
						fmt.Printf("%s%d) %s\033[0m\n", color, total, attr.Val)
					}
				}
			}
			for child := n.FirstChild; child != nil; child = child.NextSibling {
				walk(child)
			}
		}
		walk(doc)
		color := "\033[31m"
		if total > 0 && total == correct {
			color = "\033[32m"
		}
		fmt.Printf("%sTOTAL: %d/%d\033[0m\n", color, correct, total)
		return nil
	}
}

func show_title(cpid string) error {
	body, err := responseBody(client.Get(PROBLEM_URL + url.QueryEscape(cpid)))
	if err != nil {
		return err
	}
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return err
	}
	var headings []string
	var walk func(*html.Node, bool)
	walk = func(n *html.Node, panel bool) {
		if n.Type == html.ElementNode && n.Data == "div" {
			for _, a := range n.Attr {
				if a.Key == "class" {
					for _, class := range strings.Fields(a.Val) {
						if class == "panel" {
							panel = true
						}
					}
				}
			}
		}
		if panel && n.Type == html.ElementNode && n.Data == "h2" {
			var text func(*html.Node) string
			text = func(node *html.Node) string {
				s := ""
				if node.Type == html.TextNode {
					s = node.Data
				}
				for c := node.FirstChild; c != nil; c = c.NextSibling {
					s += text(c)
				}
				return s
			}
			headings = append(headings, strings.TrimSpace(text(n)))
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c, panel)
		}
	}
	walk(doc, false)
	if len(headings) < 2 {
		return errors.New("problem title not found")
	}
	fmt.Println(headings[1])
	return nil
}

func run() error {
	var login bool
	var filename, language, cpid string
	flag.BoolVar(&login, "login", false, "Reset saved credentials")
	flag.StringVar(&filename, "f", "", "File to submit")
	flag.StringVar(&filename, "file", "", "File to submit")
	flag.StringVar(&language, "l", "", "Language override")
	flag.StringVar(&language, "language", "", "Language override")
	flag.StringVar(&cpid, "i", "", "Problem ID")
	flag.StringVar(&cpid, "cpid", "", "Problem ID")
	flag.Parse()
	if flag.NArg() != 0 {
		return errors.New("unexpected positional arguments")
	}
	dir, err := get_config_dir()
	if err != nil {
		return err
	}
	path := filepath.Join(dir, "creds.json")
	if login {
		return create_config_file(dir)
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if err := create_config_file(dir); err != nil {
			return err
		}
		fmt.Println("Config created")
		return nil
	}
	if err != nil {
		return err
	}
	if filename == "" {
		return errors.New("-f/--file is required for submission")
	}
	var c config
	if err := json.Unmarshal(data, &c); err != nil {
		return fmt.Errorf("invalid config (use --login to recreate): %w", err)
	}
	if language == "" {
		language = c.Language
	}
	lang, ok := LANGUAGES[language]
	if !ok {
		return fmt.Errorf("unknown language %q", language)
	}
	if cpid == "" && c.FilenameID == "Yes" {
		cpid = strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename))
	}
	if cpid == "" {
		return errors.New("-i/--cpid is required unless filename is the problem ID")
	}
	if _, err := strconv.ParseUint(cpid, 10, 64); err != nil {
		return errors.New("problem ID must be numeric")
	}
	if err := auth(c.Username, c.Password); err != nil {
		return fmt.Errorf("authentication: %w", err)
	}
	text, err := submit_problem(cpid, lang, filename)
	if err != nil {
		return fmt.Errorf("submission: %w", err)
	}
	if err := show_title(cpid); err != nil {
		fmt.Fprintln(os.Stderr, "Warning:", err)
	}
	return get_results(text)
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}
