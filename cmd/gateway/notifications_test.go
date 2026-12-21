package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	appPB "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/application/v1"
	pb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/notification/v1"
	applicationDTO "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/application"
	dto "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/notification"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/pagination"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/application/clients"
	appDelivery "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/application/delivery"
	appRepo "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/application/repository"
	appUsecase "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/application/usecase"
	delivery "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/notification/delivery"
	repo "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/notification/repository"
	usecase "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/services/notification/usecase"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

func notificationGateway(t *testing.T, store usecase.NotificationRepository, source usecase.NotificationSource, views appUsecase.ViewRepository) (*gateway, func(int64, models.Role) string, clients.Notifications) {
	t.Helper()
	manager, cfg := testConfig(t)
	listener := bufconn.Listen(1 << 20)
	server := grpc.NewServer()
	pb.RegisterNotificationServiceServer(server, delivery.NewNotificationServer(usecase.NewNotificationUsecase(store, source)))
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	appListener := bufconn.Listen(1 << 20)
	appServer := grpc.NewServer()
	appPB.RegisterApplicationViewServiceServer(appServer, &appDelivery.ViewServer{Views: &appUsecase.Views{Repo: views}})
	go func() { _ = appServer.Serve(appListener) }()
	t.Cleanup(appServer.Stop)
	dial := grpc.WithContextDialer(func(ctx context.Context, addr string) (net.Conn, error) {
		switch addr {
		case "notification":
			return listener.DialContext(ctx)
		case "application":
			return appListener.DialContext(ctx)
		default:
			return nil, errors.New("unknown service")
		}
	})
	conn, err := grpc.NewClient(cfg.NotificationGRPCAddr, grpc.WithTransportCredentials(insecure.NewCredentials()), dial)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	gw, err := buildGateway(t.Context(), cfg, dial)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = gw.Close() })
	return gw, func(id int64, role models.Role) string { return accessToken(t, manager, id, role) }, clients.Notifications{Client: pb.NewNotificationServiceClient(conn)}
}

func notificationRequest(gw http.Handler, token, method, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/api/"+path, nil)
	if token != "" {
		req.AddCookie(&http.Cookie{Name: "access_token", Value: token})
	}
	req.AddCookie(&http.Cookie{Name: "csrf_token", Value: "test"})
	req.Header.Set("X-CSRF-Token", "test")
	req.Header.Set("X-User-Id", "999")
	w := httptest.NewRecorder()
	gw.ServeHTTP(w, req)
	return w
}

func TestNotificationAuthorization(t *testing.T) {
	gw, token, _ := notificationGateway(t, nil, nil, nil)
	valid := token(10, models.RoleSeeker)
	for _, tc := range []struct{ method, path string }{
		{"GET", "notifications"}, {"GET", "notifications/unread-count"}, {"GET", "me/indicators"}, {"GET", "notifications/stream"},
		{"PATCH", "notifications/2/dismiss"}, {"PATCH", "notifications/2/read"}, {"PATCH", "notifications/read-all"}, {"PATCH", "applications/4/seen"},
	} {
		for _, cookie := range []string{"", "invalid"} {
			if w := notificationRequest(gw, cookie, tc.method, tc.path); w.Code != 401 {
				t.Errorf("%s: %d", tc.path, w.Code)
			}
		}
		if tc.method == "PATCH" {
			r := httptest.NewRequest(tc.method, "/api/"+tc.path, nil)
			r.AddCookie(&http.Cookie{Name: "access_token", Value: valid})
			w := httptest.NewRecorder()
			gw.ServeHTTP(w, r)
			if w.Code != 403 {
				t.Fatalf("missing CSRF: %d", w.Code)
			}
		}
	}
	for _, path := range []string{"notifications?limit=0", "notifications?cursor=abc", "notifications?page=1", "notifications?limit=101"} {
		if w := notificationRequest(gw, valid, "GET", path); w.Code != 400 {
			t.Fatalf("%s: %d", path, w.Code)
		}
	}
	for _, path := range []string{"notifications/0/read", "notifications/0/dismiss", "notifications/read-all?through_id=-1", "applications/x/seen", "applications/1/seen?through=invalid"} {
		if w := notificationRequest(gw, valid, "PATCH", path); w.Code != 400 {
			t.Fatalf("%s: %d", path, w.Code)
		}
	}
}

func openNotifications(t *testing.T, base, token, last string) *bufio.Scanner {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	t.Cleanup(cancel)
	req, err := http.NewRequestWithContext(ctx, "GET", base+"/api/notifications/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})
	req.Header.Set("Last-Event-ID", last)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = res.Body.Close() })
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream") || res.Header.Get("X-Accel-Buffering") != "no" {
		t.Fatalf("stream headers %d %v", res.StatusCode, res.Header)
	}
	scanner := bufio.NewScanner(res.Body)
	if !scanner.Scan() || !strings.HasPrefix(scanner.Text(), "id: ") || !scanner.Scan() || scanner.Text() != "event: ready" {
		t.Fatal("missing initial cursor")
	}
	return scanner
}

func nextNotification(t *testing.T, s *bufio.Scanner, userID int64, kind string) dto.NotificationResponse {
	t.Helper()
	for s.Scan() {
		if s.Text() != "event: notification" {
			continue
		}
		var n dto.NotificationResponse
		if !s.Scan() || json.Unmarshal([]byte(strings.TrimPrefix(s.Text(), "data: ")), &n) != nil || n.Type != kind || n.UserID != userID || n.ID <= 0 || n.CreatedAt.IsZero() || n.Title == "" || n.Text == "" {
			t.Fatalf("unexpected stream item %+v", n)
		}
		return n
	}
	t.Fatalf("missing %s: %v", kind, s.Err())
	return dto.NotificationResponse{}
}

func TestNotificationsPostgres(t *testing.T) {
	dsn := os.Getenv("NOTIFICATION_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires an isolated migrated PostgreSQL with runtime roles")
	}
	ctx := t.Context()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	insert := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := db.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	user := func(role string) int64 {
		id := insert("INSERT INTO app_user(email,password_hash,role) VALUES($1,'unused',$2) RETURNING user_id", fmt.Sprintf("%d-%s@example.invalid", time.Now().UnixNano(), role), role)
		t.Cleanup(func() { _, _ = db.Exec(context.Background(), "DELETE FROM app_user WHERE user_id=$1", id) })
		return id
	}
	seeker, employer, other := user("seeker"), user("employer"), user("seeker")
	exec("INSERT INTO employer_profile(user_id,company_name) VALUES($1,'Example')", employer)
	exec("INSERT INTO seeker_profile(user_id,first_name,last_name) VALUES($1,'Анна','Иванова')", seeker)
	resume := insert("INSERT INTO resume(seeker_id,title,target_position) VALUES($1,'Resume','Engineer') RETURNING resume_id", seeker)
	vacancy := insert("INSERT INTO vacancy(employer_id) VALUES($1) RETURNING vacancy_id", employer)
	t.Cleanup(func() { _, _ = db.Exec(context.Background(), "DELETE FROM vacancy WHERE vacancy_id=$1", vacancy) })
	exec("INSERT INTO vacancy_history(vacancy_id,version,title,responsibilities,requirements) VALUES($1,1,'Go developer','Develop','Go')", vacancy)
	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	query := parsed.Query()
	query.Set("role", "hirenoon_application")
	parsed.RawQuery = query.Encode()
	appPool, err := pgxpool.New(ctx, parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(appPool.Close)
	query.Set("role", "hirenoon_notification")
	parsed.RawQuery = query.Encode()
	notifPool, err := pgxpool.New(ctx, parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(notifPool.Close)
	if _, err = appPool.Exec(ctx, "SELECT user_id FROM notification LIMIT 1"); err == nil {
		t.Fatal("application can read notifications")
	}
	if _, err = notifPool.Exec(ctx, "SELECT application_id FROM application LIMIT 1"); err == nil {
		t.Fatal("notification can read applications")
	}
	source := &repo.NotificationListener{}
	go source.Run(ctx, parsed.String())
	store := appRepo.NewPostgresRepository(appPool)
	gw, token, publisher := notificationGateway(t, repo.NewPostgresRepository(notifPool), source, store)
	worker := appUsecase.Dispatcher{Queue: store, Publisher: publisher}
	flush := func() {
		t.Helper()
		if _, err := worker.Dispatch(ctx); err != nil {
			t.Fatal(err)
		}
	}
	server := httptest.NewServer(gw)
	t.Cleanup(server.Close)
	applicant, owner, outsider := token(seeker, models.RoleSeeker), token(employer, models.RoleEmployer), token(other, models.RoleSeeker)
	request := func(cookie, method, path string, code int) string {
		t.Helper()
		w := notificationRequest(gw, cookie, method, path)
		if w.Code != code {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	check := func(cookie string, unread, updates, fresh int64) {
		t.Helper()
		var response struct {
			Data dto.IndicatorsResponse `json:"data"`
		}
		if err := json.Unmarshal([]byte(request(cookie, "GET", "me/indicators", 200)), &response); err != nil {
			t.Fatal(err)
		}
		want := dto.IndicatorsResponse{UnreadNotificationsCount: unread, UnseenApplicationUpdatesCount: updates, NewApplicationsCount: fresh}
		if response.Data != want {
			t.Fatalf("got %+v want %+v", response.Data, want)
		}
		if !strings.Contains(request(cookie, "GET", "notifications/unread-count", 200), fmt.Sprintf(`"unread_count":%d`, unread)) {
			t.Fatal("wrong unread count")
		}
	}
	list := func(cookie, path string) pagination.Response[dto.NotificationResponse] {
		t.Helper()
		var result struct {
			Data pagination.Response[dto.NotificationResponse] `json:"data"`
		}
		if err := json.Unmarshal([]byte(request(cookie, "GET", path, 200)), &result); err != nil {
			t.Fatal(err)
		}
		return result.Data
	}
	check(owner, 0, 0, 0)
	employerStream := openNotifications(t, server.URL, owner, "")
	seekerStream := openNotifications(t, server.URL, applicant, "")
	input := models.Application{SeekerID: seeker, ResumeID: resume, VacancyID: vacancy, VacancyVersion: 1}
	created, err := store.Create(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.Create(ctx, input); err == nil {
		t.Fatal("duplicate application accepted")
	}
	events, err := store.PendingEvents(ctx, 50)
	if err != nil || len(events) != 1 {
		t.Fatalf("outbox %v %v", events, err)
	}
	if err = publisher.Publish(ctx, events[0]); err != nil {
		t.Fatal(err)
	}
	flush()
	n := nextNotification(t, employerStream, employer, "application_created")
	if n.ApplicationID == nil || *n.ApplicationID != created.ID || n.VacancyID == nil || *n.VacancyID != vacancy {
		t.Fatal("missing navigation")
	}
	check(owner, 1, 0, 1)
	check(outsider, 0, 0, 0)
	seen := fmt.Sprintf("applications/%d/seen", created.ID)
	read := fmt.Sprintf("notifications/%d/read", n.ID)
	request(outsider, "PATCH", read, 404)
	request(outsider, "PATCH", seen, 404)
	request(applicant, "PATCH", read, 404)
	request(outsider, "PATCH", "notifications/read-all", 204)
	if len(list(outsider, "notifications?user_id="+strconv.FormatInt(employer, 10)).Items) != 0 {
		t.Fatal("foreign list")
	}
	request(owner, "PATCH", read, 204)
	first := list(owner, "notifications").Items[0].ReadAt
	request(owner, "PATCH", read, 204)
	if first == nil || !first.Equal(*list(owner, "notifications").Items[0].ReadAt) {
		t.Fatal("read timestamp changed")
	}
	check(owner, 0, 0, 1)
	request(owner, "PATCH", seen, 204)
	request(owner, "PATCH", seen, 204)
	check(owner, 0, 0, 0)
	flush()
	check(applicant, 0, 0, 0)
	if insert("SELECT count(*) FROM application_status_history WHERE application_id=$1", created.ID) != 1 {
		t.Fatal("view changed status")
	}
	tx, err := appPool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, "INSERT INTO application_status_history(application_id,status) VALUES($1,'offer')", created.ID); err != nil {
		t.Fatal(err)
	}
	if err = tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	flush()
	check(applicant, 0, 0, 0)
	update := func(value models.ApplicationStatusValue) time.Time {
		t.Helper()
		change := applicationDTO.UpdateStatusInput{ApplicationID: created.ID, EmployerID: employer, Status: value}
		if value == models.ApplicationRejected {
			reason := models.RejectionSkillsMismatch
			change.ReasonCode = &reason
		}
		result, err := store.UpdateStatus(ctx, change)
		if err != nil {
			t.Fatal(err)
		}
		flush()
		return result.StatusChangedAt
	}
	through := update("reviewing")
	viewed := nextNotification(t, seekerStream, seeker, "application_viewed")
	update("reviewing")
	check(applicant, 1, 1, 0)
	update("interview")
	interview := nextNotification(t, seekerStream, seeker, "application_interview")
	check(applicant, 2, 2, 0)
	request(applicant, "PATCH", seen+"?through="+url.QueryEscape(through.Format(time.RFC3339Nano)), 204)
	check(applicant, 2, 1, 0)
	request(applicant, "PATCH", "notifications/read-all", 204)
	request(applicant, "PATCH", "notifications/read-all", 204)
	check(applicant, 0, 1, 0)
	request(applicant, "PATCH", seen, 204)
	check(applicant, 0, 0, 0)
	update("offer")
	var snapshot struct {
		Data dto.NotificationPage `json:"data"`
	}
	if err = json.Unmarshal([]byte(request(applicant, "GET", "notifications?limit=1", 200)), &snapshot); err != nil {
		t.Fatal(err)
	}
	if snapshot.Data.ReadThrough == 0 || len(snapshot.Data.Items) != 1 || snapshot.Data.Items[0].ReadAt != nil {
		t.Fatal("missing snapshot")
	}
	update("rejected")
	update("rejected")
	check(applicant, 2, 2, 0)
	resumed := openNotifications(t, server.URL, applicant, strconv.FormatInt(interview.ID, 10))
	offer := nextNotification(t, seekerStream, seeker, "application_offer")
	rejected := nextNotification(t, seekerStream, seeker, "application_rejected")
	request(applicant, "PATCH", fmt.Sprintf("notifications/read-all?through_id=%d", snapshot.Data.ReadThrough), 204)
	check(applicant, 1, 2, 0)
	page := list(applicant, "notifications?limit=2")
	if page.Pagination.Total != 4 || page.Pagination.NextCursor == nil || len(page.Items) != 2 || page.Items[0].ID != rejected.ID || page.Items[1].ID != offer.ID {
		t.Fatalf("page %+v", page)
	}
	page = list(applicant, "notifications?limit=2&cursor="+*page.Pagination.NextCursor)
	if page.Pagination.NextCursor != nil || len(page.Items) != 2 || page.Items[0].ID != interview.ID || page.Items[1].ID != viewed.ID {
		t.Fatalf("second page %+v", page)
	}
	if list(applicant, "notifications").Items[1].ReadAt == nil {
		t.Fatal("snapshot not read")
	}
	dismiss := fmt.Sprintf("notifications/%d/dismiss", rejected.ID)
	request(outsider, "PATCH", dismiss, 404)
	check(applicant, 1, 2, 0)
	request(applicant, "PATCH", dismiss, 204)
	request(applicant, "PATCH", dismiss, 204)
	check(applicant, 0, 2, 0)
	if list(applicant, "notifications").Pagination.Total != 3 {
		t.Fatal("dismissed item visible")
	}
	update("interview")
	nextNotification(t, resumed, seeker, "application_interview")
	err = pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET LOCAL ROLE hirenoon_vacancy"); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "DELETE FROM vacancy WHERE vacancy_id=$1", vacancy)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	flush()
	check(applicant, 2, 0, 0)
	page = list(applicant, "notifications")
	if len(page.Items) != 5 || page.Items[0].ApplicationID != nil || page.Items[0].VacancyID != nil || !strings.Contains(page.Items[0].Text, "Go developer") {
		t.Fatalf("deleted vacancy %+v", page)
	}
}

type testNotificationStore struct {
	usecase.NotificationRepository
}

func (testNotificationStore) StreamStart(context.Context, int64) (int64, time.Time, error) {
	return 12, time.Now(), nil
}

func (testNotificationStore) NotificationsAfter(_ context.Context, user, after int64, _ int) ([]models.Notification, error) {
	if after < 12 {
		return nil, errors.New("historical replay")
	}
	if after >= 13 {
		return nil, nil
	}
	return []models.Notification{{ID: 13, ApplicationID: new(int64(1)), UserID: user, Title: "Изменился статус", Type: "application_interview", Text: "Новый статус", CreatedAt: time.Now()}}, nil
}

func (testNotificationStore) ListNotifications(_ context.Context, user int64, _ pagination.Params) ([]models.Notification, int64, int64, error) {
	if user == 8 {
		return nil, 0, 0, context.DeadlineExceeded
	}
	return nil, 0, 0, errors.New("private database message")
}

func TestNotificationStreamResumeAndErrors(t *testing.T) {
	gw, token, _ := notificationGateway(t, testNotificationStore{}, &repo.NotificationListener{}, nil)
	user := token(7, models.RoleEmployer)
	if w := notificationRequest(gw, user, "GET", "notifications"); w.Code != 500 || strings.Contains(w.Body.String(), "private database message") {
		t.Fatalf("internal error %d %s", w.Code, w.Body.String())
	}
	if w := notificationRequest(gw, user, "GET", "notifications/stream?after_id=-1"); w.Code != 400 {
		t.Fatalf("unexpected status %d", w.Code)
	}
	if w := notificationRequest(gw, token(8, models.RoleSeeker), "GET", "notifications"); w.Code != http.StatusGatewayTimeout {
		t.Fatalf("timeout %d", w.Code)
	}
	server := httptest.NewServer(gw)
	t.Cleanup(server.Close)
	stream := openNotifications(t, server.URL, user, "11")
	if event := nextNotification(t, stream, 7, "application_interview"); event.ID != 13 {
		t.Fatalf("wrong live id %d", event.ID)
	}
}
