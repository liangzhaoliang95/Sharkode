package main

import (
	"crypto/tls"
	"errors"
	"net"
	"net/mail"
	"net/smtp"
	"os"
	"time"
)

type smtpSettings struct{ host, port, user, from, password string }

func readSMTP() (smtpSettings, error) {
	s := smtpSettings{host: os.Getenv("SMTP_HOST"), port: os.Getenv("SMTP_PORT"), user: os.Getenv("SMTP_USER"), from: os.Getenv("SMTP_FROM")}
	if s.from == "" {
		s.from = s.user
	}
	a, err := mail.ParseAddress(s.from)
	if err != nil || a.Address != s.from || s.host == "" || s.user == "" || (s.port != "465" && s.port != "587") {
		return s, errors.New("check SMTP_HOST, SMTP_PORT (465/587), SMTP_USER and SMTP_FROM")
	}
	s.password = os.Getenv("SMTP_PASSWORD")
	if s.password == "" {
		return s, errors.New("empty SMTP password")
	}
	return s, nil
}

func smtpReady() bool { _, err := readSMTP(); return err == nil }

func sendSMTP(m letter) (result error) {
	stage := "config"
	defer func() { smtpResult(stage, result) }()
	s, err := readSMTP()
	if err != nil {
		return err
	}
	stage = "message"
	data, err := m.messageFrom(s.from, s.from, "@MAIL_SITE@")
	if err != nil {
		return err
	}
	stage = "connect"
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(s.host, s.port), 5*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err = conn.SetDeadline(time.Now().Add(12 * time.Second)); err != nil {
		return err
	}
	cfg := &tls.Config{ServerName: s.host, MinVersion: tls.VersionTLS12}
	if s.port == "465" {
		stage = "tls_handshake"
		secure := tls.Client(conn, cfg)
		if err = secure.Handshake(); err != nil {
			return err
		}
		conn = secure
	}
	stage = "greeting"
	c, err := smtp.NewClient(conn, s.host)
	if err != nil {
		return err
	}
	defer c.Close()
	if s.port == "587" {
		stage = "tls_starttls"
		if err = c.StartTLS(cfg); err != nil {
			return err
		}
	}
	stage = "auth"
	if err = c.Auth(smtp.PlainAuth("", s.user, s.password, s.host)); err != nil {
		return err
	}
	stage = "from"
	if err = c.Mail(s.from); err != nil {
		return err
	}
	stage = "recipient"
	if err = c.Rcpt(m.To); err != nil {
		return err
	}
	stage = "data"
	w, err := c.Data()
	if err != nil {
		return err
	}
	stage = "write"
	if _, err = w.Write(data); err != nil {
		return err
	}
	stage = "accept"
	return w.Close()
}
