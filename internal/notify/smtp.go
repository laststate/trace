package notify

import (
	"crypto/tls"
	"fmt"
	"net"
	"net/smtp"
	"time"
)

// hybridCurvePreferences prefers the X25519MLKEM768 post-quantum hybrid
// group for TLS 1.3, then classical groups.
func hybridCurvePreferences() []tls.CurveID {
	return []tls.CurveID{tls.X25519MLKEM768, tls.X25519, tls.CurveP256}
}

// requireStartTLS returns an error when authentication would be attempted
// without an encrypted channel. Sending credentials in plaintext is not
// acceptable; prefer a TLS provider API where possible.
func requireStartTLS(user string, hasStartTLS bool) error {
	if user != "" && !hasStartTLS {
		return fmt.Errorf("smtp server does not offer STARTTLS; refusing to send credentials in plaintext")
	}
	return nil
}

func sendMailStartTLS(addr string, auth smtp.Auth, user string, from string, to []string, msg []byte) error {
	host := addr
	if h, _, err := net.SplitHostPort(addr); err == nil {
		host = h
	}
	dialer := net.Dialer{Timeout: 10 * time.Second}
	conn, err := dialer.Dial("tcp", addr)
	if err != nil {
		return err
	}
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close()
		return err
	}
	defer c.Close()

	hasStartTLS := false
	if ok, _ := c.Extension("STARTTLS"); ok {
		hasStartTLS = true
	}
	if err := requireStartTLS(user, hasStartTLS); err != nil {
		_ = c.Quit()
		return err
	}
	if hasStartTLS {
		if err := c.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12, CurvePreferences: hybridCurvePreferences()}); err != nil {
			_ = c.Quit()
			return err
		}
	}
	if auth != nil {
		if err := c.Auth(auth); err != nil {
			_ = c.Quit()
			return err
		}
	}
	if err := c.Mail(from); err != nil {
		return err
	}
	for _, rcpt := range to {
		if err := c.Rcpt(rcpt); err != nil {
			return err
		}
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}
