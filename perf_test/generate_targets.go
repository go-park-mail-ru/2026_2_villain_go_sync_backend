//go:build ignore

package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const (
	baseURL   = "http://localhost:8080"
	password  = "PerfTest2026!"
	container = "villain-postgres"
	outputDir = "perf_test/.runtime"
)

var client = &http.Client{
	Timeout: 30 * time.Second,
}

type Target struct {
	Method string      `json:"method"`
	URL    string      `json:"url"`
	Header http.Header `json:"header"`
	Body   []byte      `json:"body,omitempty"`
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

// Выполнение SQL внутри контейнера PostgreSQL.
func query(sql string) [][]string {
	cmd := exec.Command(
		"docker", "exec", "-i", container,
		"sh", "-c",
		`PGPASSWORD="$POSTGRES_PASSWORD" psql -X -q -t --csv -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"`,
	)

	cmd.Stdin = strings.NewReader(sql)
	cmd.Stderr = os.Stderr

	output, err := cmd.Output()
	check(err)

	rows, err := csv.NewReader(bytes.NewReader(output)).ReadAll()
	check(err)

	return rows
}

// Авторизация и получение необходимых cookie.
func login(email string) (http.Header, error) {
	body, err := json.Marshal(map[string]string{
		"email":    email,
		"password": password,
	})
	if err != nil {
		return nil, err
	}

	resp, err := client.Post(
		baseURL+"/api/login",
		"application/json",
		bytes.NewReader(body),
	)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	_, err = io.Copy(io.Discard, resp.Body)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf(
			"login %s: HTTP %d", email, resp.StatusCode,
		)
	}

	var access, csrf string

	for _, cookie := range resp.Cookies() {
		switch cookie.Name {
		case "access_token":
			access = cookie.Value
		case "csrf_token":
			csrf = cookie.Value
		}
	}

	if access == "" || csrf == "" {
		return nil, fmt.Errorf("missing cookies for %s", email)
	}

	return http.Header{
		"Content-Type": {"application/json"},
		"Cookie": {
			"access_token=" + access + "; csrf_token=" + csrf,
		},
		"X-CSRF-Token": {csrf},
	}, nil
}

func main() {
	check(os.MkdirAll(outputDir, 0700))

	if len(os.Args) > 1 && os.Args[1] == "--read-only" {
		generateReadTarget()
		return
	}

	seekers := query(`
		SELECT u.email, r.resume_id
		FROM app_user u
		JOIN resume r ON r.seeker_id = u.user_id
		WHERE u.email LIKE 'perf.seeker.%@example.org'
		  AND r.deleted_at IS NULL
		ORDER BY u.user_id;
	`)

	vacancies := query(`
		SELECT v.vacancy_id
		FROM vacancy v
		JOIN app_user u ON u.user_id = v.employer_id
		WHERE u.email = 'perf.employer@example.org'
		ORDER BY v.vacancy_id;
	`)

	if len(seekers) != 1000 || len(vacancies) != 100 {
		log.Fatalf(
			"unexpected counts: seekers=%d, vacancies=%d",
			len(seekers), len(vacancies),
		)
	}

	// Авторизация соискателей в 4 параллельных горутинах.
	type LoginResult struct {
		Index  int
		Header http.Header
		Err    error
	}

	jobs := make(chan int)
	results := make(chan LoginResult)

	for worker := 0; worker < 4; worker++ {
		go func() {
			for i := range jobs {
				header, err := login(seekers[i][0])
				results <- LoginResult{i, header, err}
			}
		}()
	}

	go func() {
		for i := range seekers {
			jobs <- i
		}
		close(jobs)
	}()

	headers := make([]http.Header, len(seekers))

	for i := range seekers {
		result := <-results
		check(result.Err)

		headers[result.Index] = result.Header

		if (i+1)%100 == 0 {
			fmt.Printf("Authorized: %d/1000\n", i+1)
		}
	}

	// Генерация запросов создания откликов.
	createFile, err := os.OpenFile(
		outputDir+"/create.jsonl",
		os.O_CREATE|os.O_WRONLY|os.O_TRUNC,
		0600,
	)
	check(err)

	encoder := json.NewEncoder(createFile)

	for round := range vacancies {
		for i, seeker := range seekers {
			vacancyID := vacancies[(i+round)%len(vacancies)][0]

			resumeID, err := strconv.ParseInt(seeker[1], 10, 64)
			check(err)

			body, err := json.Marshal(map[string]any{
				"resume_id":    resumeID,
				"cover_letter": "Прошу рассмотреть мою кандидатуру.",
			})
			check(err)

			check(encoder.Encode(Target{
				Method: "POST",
				URL: baseURL + "/api/vacancies/" +
					vacancyID + "/applications",
				Header: headers[i],
				Body:   body,
			}))
		}
	}

	check(createFile.Close())

	// Генерация запроса чтения для работодателя.
	employerHeader, err := login("perf.employer@example.org")
	check(err)

	readFile, err := os.OpenFile(
		outputDir+"/read.jsonl",
		os.O_CREATE|os.O_WRONLY|os.O_TRUNC,
		0600,
	)
	check(err)

	check(json.NewEncoder(readFile).Encode(Target{
		Method: "GET",
		URL:    baseURL + "/api/employer/applications",
		Header: employerHeader,
	}))

	check(readFile.Close())

	fmt.Println("Generated 100000 POST targets and 1 GET target")
}

func generateReadTarget() {
	header, err := login("perf.employer@example.org")
	check(err)

	file, err := os.OpenFile(
		outputDir+"/read.jsonl",
		os.O_CREATE|os.O_WRONLY|os.O_TRUNC,
		0600,
	)
	check(err)

	check(json.NewEncoder(file).Encode(Target{
		Method: "GET",
		URL:    baseURL + "/api/employer/applications",
		Header: header,
	}))

	check(file.Close())

	fmt.Println("Generated GET target")
}
