// Package notify sends alerts to a phone through ntfy, and by email.
package notify

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/store"
)

// On reports whether alerts go anywhere besides the desktop.
func On(n store.Notify) bool { return n.Ntfy != "" || n.SMTPHost != "" }

func Check(n store.Notify) error {
	if n.Ntfy != "" {
		u, err := url.Parse(n.Ntfy)
		if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" || strings.Trim(u.Path, "/") == "" {
			return errors.New("the ntfy address looks like https://ntfy.sh/your-topic")
		}
	}
	if n.SMTPHost == "" {
		return nil
	}
	if n.SMTPPort < 1 || n.SMTPPort > 65535 {
		return errors.New("the mail server's port must be from 1 to 65535")
	}
	if strings.ContainsAny(n.SMTPHost, " \r\n/") {
		return errors.New("the mail server's address looks like smtp.example.com")
	}
	for _, a := range []string{n.From, n.To} {
		if _, err := mail.ParseAddress(a); err != nil {
			return errors.New("enter a complete email address for both From and To")
		}
	}
	return nil
}

// Send delivers one alert everywhere it should go.
func Send(ctx context.Context, n store.Notify, server, title, text string, urgent bool) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var errs []error
	if n.Ntfy != "" {
		errs = append(errs, ntfy(ctx, n.Ntfy, server+": "+title, text, urgent))
	}
	if n.SMTPHost != "" {
		if err := email(ctx, n, server+": "+title, text); err != nil {
			errs = append(errs, fmt.Errorf("email: %w", err))
		}
	}
	return errors.Join(errs...)
}

func ntfy(ctx context.Context, to, title, text string, urgent bool) error {
	req, err := http.NewRequestWithContext(ctx, "POST", to, strings.NewReader(text))
	if err != nil {
		return err
	}
	req.Header.Set("Title", mime.QEncoding.Encode("utf-8", title))
	if urgent {
		req.Header.Set("Priority", "high")
		req.Header.Set("Tags", "warning")
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("ntfy: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(res.Body, 300))
		return fmt.Errorf("ntfy answered %s %s", res.Status, msg)
	}
	return nil
}

func email(ctx context.Context, n store.Notify, title, text string) error {
	addr := net.JoinHostPort(n.SMTPHost, strconv.Itoa(n.SMTPPort))
	conf := &tls.Config{ServerName: n.SMTPHost}
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	defer conn.Close()
	if t, ok := ctx.Deadline(); ok {
		conn.SetDeadline(t)
	}
	if n.SMTPPort == 465 { // encrypted from the first byte
		conn = tls.Client(conn, conf)
	}
	c, err := smtp.NewClient(conn, n.SMTPHost)
	if err != nil {
		return err
	}
	if ok, _ := c.Extension("STARTTLS"); ok && n.SMTPPort != 465 {
		if err := c.StartTLS(conf); err != nil {
			return err
		}
	}
	if n.SMTPUser != "" {
		if err := c.Auth(smtp.PlainAuth("", n.SMTPUser, n.SMTPPassword, n.SMTPHost)); err != nil { // refuses without encryption
			return err
		}
	}
	from, err := mail.ParseAddress(n.From)
	if err != nil {
		return err
	}
	to, err := mail.ParseAddress(n.To)
	if err != nil {
		return err
	}
	if err := c.Mail(from.Address); err != nil {
		return err
	}
	if err := c.Rcpt(to.Address); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n%s\r\n",
		from, to, mime.QEncoding.Encode("utf-8", title), time.Now().Format(time.RFC1123Z), strings.ReplaceAll(text, "\n", "\r\n"))
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}
