package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"os"
	"strings"
	"time"
	"unicode/utf8"
)

// ---------------------------------------------------------------
// contact form
// ---------------------------------------------------------------

type contactRequest struct {
	First   string `json:"first"`
	Last    string `json:"last"`
	Email   string `json:"email"`
	Msg     string `json:"msg"`
	Website string `json:"website"` // honeypot: real users leave it empty
}

// oneLine strips CR/LF so user input can never inject mail headers.
func oneLine(s string) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.TrimSpace(s)
}

func clientIP(r *http.Request) string {
	// If you run behind a reverse proxy, set it to pass X-Forwarded-For
	// and swap this for that header.
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// allow permits one submission per IP every 20 seconds.
func (s *server) allow(ip string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()

	for k, t := range s.lastHit {
		if now.Sub(t) > time.Hour {
			delete(s.lastHit, k)
		}
	}

	if t, ok := s.lastHit[ip]; ok && now.Sub(t) < 20*time.Second {
		return false
	}

	s.lastHit[ip] = now
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *server) handleContact(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method"})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)

	var req contactRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
		return
	}

	// Bots fill the hidden field. Pretend success, send nothing.
	if strings.TrimSpace(req.Website) != "" {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}

	req.First = oneLine(req.First)
	req.Last = oneLine(req.Last)
	req.Email = oneLine(req.Email)
	req.Msg = strings.TrimSpace(req.Msg)

	if req.First == "" || utf8.RuneCountInString(req.First) > 100 ||
		utf8.RuneCountInString(req.Last) > 100 ||
		req.Msg == "" || utf8.RuneCountInString(req.Msg) > 5000 {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "invalid"})
		return
	}

	addr, err := mail.ParseAddress(req.Email)
	if err != nil || addr.Address != req.Email {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "email"})
		return
	}

	if !s.allow(clientIP(r)) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "slow down"})
		return
	}

	if err := s.deliver(req); err != nil {
		log.Printf("contact delivery failed: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "delivery"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// deliver sends mail when SMTP is configured, otherwise appends to a
// local JSONL file so nothing is lost during development.
func (s *server) deliver(req contactRequest) error {
	if s.cfg.smtpHost != "" && s.cfg.mailTo != "" && s.cfg.mailFrom != "" {
		return s.sendMail(req)
	}
	return s.appendFile(req)
}

func (s *server) sendMail(req contactRequest) error {
	name := strings.TrimSpace(req.First + " " + req.Last)

	headers := []string{
		"From: " + s.cfg.mailFrom,
		"To: " + s.cfg.mailTo,
		"Reply-To: " + req.Email,
		"Subject: " + mimeSubject("Portfolio: sporočilo od "+name),
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
		"Content-Transfer-Encoding: 8bit",
	}

	text := fmt.Sprintf("Ime: %s\nEmail: %s\n\n%s\n", name, req.Email, req.Msg)
	msg := strings.Join(headers, "\r\n") + "\r\n\r\n" + text

	var auth smtp.Auth
	if s.cfg.smtpUser != "" {
		auth = smtp.PlainAuth("", s.cfg.smtpUser, s.cfg.smtpPass, s.cfg.smtpHost)
	}

	return smtp.SendMail(
		net.JoinHostPort(s.cfg.smtpHost, s.cfg.smtpPort),
		auth,
		s.cfg.mailFrom,
		[]string{s.cfg.mailTo},
		[]byte(msg),
	)
}

func mimeSubject(s string) string {
	s = oneLine(s)
	for _, r := range s {
		if r > 127 {
			return "=?UTF-8?B?" + base64.StdEncoding.EncodeToString([]byte(s)) + "?="
		}
	}
	return s
}

func (s *server) appendFile(req contactRequest) error {
	s.fileMu.Lock()
	defer s.fileMu.Unlock()

	f, err := os.OpenFile(s.cfg.logFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()

	line, err := json.Marshal(map[string]string{
		"time":  time.Now().UTC().Format(time.RFC3339),
		"first": req.First,
		"last":  req.Last,
		"email": req.Email,
		"msg":   req.Msg,
	})
	if err != nil {
		return err
	}

	_, err = f.Write(append(line, '\n'))
	return err
}
