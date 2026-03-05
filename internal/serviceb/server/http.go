package server

import (
	"encoding/json"
	"html/template"
	"log/slog"
	"net/http"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"github.com/dthuilot/micro-grpc-template/internal/serviceb/store"
)

// messageView is the template-friendly projection of a store.Message.
type messageView struct {
	ID            string
	FormattedTime string
	PayloadSize   int
	PrettyPayload string
}

var pageTemplate = template.Must(template.New("messages").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>Service B — Last Messages</title>
  <style>
    *, *::before, *::after { box-sizing: border-box; }
    body {
      font-family: system-ui, -apple-system, sans-serif;
      max-width: 960px; margin: 2rem auto; padding: 0 1.5rem;
      background: #f8f9fa; color: #212529;
    }
    h1 { font-size: 1.5rem; border-bottom: 2px solid #dee2e6; padding-bottom: .5rem; margin-bottom: 1rem; }
    .toolbar { display: flex; align-items: center; gap: 1rem; margin-bottom: 1.5rem; }
    .count { color: #6c757d; font-size: .875rem; }
    button {
      background: #212529; color: #fff; border: none;
      padding: .4rem 1rem; border-radius: 4px; cursor: pointer; font-size: .875rem;
    }
    button:hover { background: #495057; }
    .empty {
      text-align: center; padding: 3rem 1rem; color: #6c757d;
      border: 2px dashed #dee2e6; border-radius: 8px;
    }
    .card {
      background: #fff; border: 1px solid #dee2e6; border-radius: 8px;
      margin-bottom: 1rem; overflow: hidden;
      box-shadow: 0 1px 3px rgba(0,0,0,.06);
    }
    .card-header {
      background: #f1f3f5; padding: .5rem 1rem;
      display: flex; flex-wrap: wrap; gap: 1rem;
      font-size: .8rem; color: #495057;
      border-bottom: 1px solid #dee2e6;
    }
    .card-header span strong { color: #212529; }
    pre {
      margin: 0; padding: 1rem;
      font-family: "SFMono-Regular", Consolas, monospace;
      font-size: .82rem; line-height: 1.6;
      overflow-x: auto; white-space: pre-wrap; word-break: break-all;
    }
  </style>
</head>
<body>
  <h1>Service B — Last Messages</h1>
  <div class="toolbar">
    <span class="count">Showing <strong>{{len .}}</strong> of 5 message(s)</span>
    <button onclick="location.reload()">&#8635; Refresh</button>
  </div>
  {{if not .}}
  <div class="empty">No messages received yet.</div>
  {{else}}
  {{range .}}
  <div class="card">
    <div class="card-header">
      <span>ID: <strong>{{.ID}}</strong></span>
      <span>Received: <strong>{{.FormattedTime}}</strong></span>
      <span>Size: <strong>{{.PayloadSize}} B</strong></span>
    </div>
    <pre>{{.PrettyPayload}}</pre>
  </div>
  {{end}}
  {{end}}
</body>
</html>`))

// HTTPServer serves the last-messages page and a JSON API endpoint.
type HTTPServer struct {
	store  *store.Store
	logger *slog.Logger
	mux    *http.ServeMux
}

// NewHTTPServer wires up routes and returns the server.
func NewHTTPServer(s *store.Store, logger *slog.Logger) *HTTPServer {
	srv := &HTTPServer{store: s, logger: logger, mux: http.NewServeMux()}
	srv.mux.Handle("GET /", otelhttp.NewHandler(http.HandlerFunc(srv.handlePage), "GET /"))
	srv.mux.Handle("GET /messages", otelhttp.NewHandler(http.HandlerFunc(srv.handleJSON), "GET /messages"))
	srv.mux.Handle("GET /healthz", http.HandlerFunc(srv.handleHealth))
	return srv
}

// Handler returns the http.Handler to pass to http.Server.
func (s *HTTPServer) Handler() http.Handler {
	return s.mux
}

// handlePage renders the HTML page showing the last 5 messages.
func (s *HTTPServer) handlePage(w http.ResponseWriter, r *http.Request) {
	msgs := s.store.Last()
	views := make([]messageView, 0, len(msgs))
	for _, m := range msgs {
		views = append(views, toView(m))
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := pageTemplate.Execute(w, views); err != nil {
		s.logger.ErrorContext(r.Context(), "failed to render template", slog.String("error", err.Error()))
	}
}

// handleJSON returns the last 5 messages as a JSON array.
func (s *HTTPServer) handleJSON(w http.ResponseWriter, r *http.Request) {
	msgs := s.store.Last()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(msgs); err != nil {
		s.logger.ErrorContext(r.Context(), "failed to encode messages", slog.String("error", err.Error()))
	}
}

func (s *HTTPServer) handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}

// toView converts a store.Message into the template view model.
func toView(m *store.Message) messageView {
	size := len(m.Payload)
	pretty := prettyJSON(m.Payload)
	return messageView{
		ID:            m.ID,
		FormattedTime: m.ReceivedAt.Format("2006-01-02 15:04:05 UTC"),
		PayloadSize:   size,
		PrettyPayload: pretty,
	}
}

func prettyJSON(raw []byte) string {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return string(raw)
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return string(raw)
	}
	return string(b)
}
