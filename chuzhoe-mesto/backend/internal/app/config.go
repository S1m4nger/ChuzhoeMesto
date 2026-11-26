package app

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
)

type Config struct {
	AdminEnabled                                   bool
	DatabaseURL, WebOrigin, HTTPAddr               string
	SecureCookies                                  bool
	S3Endpoint, S3Bucket, S3AccessKey, S3SecretKey string
	EvidenceRetentionDays                          int
}

func LoadConfig() (Config, error) {
	c := Config{DatabaseURL: os.Getenv("DATABASE_URL"), WebOrigin: os.Getenv("WEB_ORIGIN"), HTTPAddr: os.Getenv("HTTP_ADDR")}
	if raw := os.Getenv("ADMIN_ENABLED"); raw != "" {
		enabled, err := strconv.ParseBool(raw)
		if err != nil {
			return c, fmt.Errorf("ADMIN_ENABLED must be true or false")
		}
		c.AdminEnabled = enabled
	}
	if c.HTTPAddr == "" {
		c.HTTPAddr = "127.0.0.1:8080"
	}
	if c.WebOrigin == "" {
		c.WebOrigin = "http://localhost:5173"
	}
	env := os.Getenv("APP_ENV")
	if env != "" && env != "development" && env != "production" {
		return c, fmt.Errorf("APP_ENV must be development or production")
	}
	c.SecureCookies = env == "production"
	u, err := url.Parse(c.WebOrigin)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" || (u.Scheme != "https" && u.Scheme != "http") {
		return c, fmt.Errorf("WEB_ORIGIN must be an HTTP origin without path")
	}
	if c.SecureCookies && u.Scheme != "https" {
		return c, fmt.Errorf("production requires HTTPS WEB_ORIGIN")
	}
	if !c.SecureCookies && u.Scheme == "http" && u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1" && u.Hostname() != "::1" {
		return c, fmt.Errorf("HTTP development origin must be loopback")
	}
	if c.DatabaseURL == "" {
		return c, fmt.Errorf("DATABASE_URL is required")
	}
	c.S3Endpoint = os.Getenv("S3_ENDPOINT")
	c.S3Bucket = os.Getenv("S3_BUCKET")
	c.S3AccessKey = os.Getenv("S3_ACCESS_KEY")
	c.S3SecretKey = os.Getenv("S3_SECRET_KEY")
	c.EvidenceRetentionDays = 30
	if raw := os.Getenv("EVIDENCE_RETENTION_DAYS"); raw != "" {
		days, e := strconv.Atoi(raw)
		if e != nil || days < 1 || days > 365 {
			return c, fmt.Errorf("EVIDENCE_RETENTION_DAYS must be 1..365")
		}
		c.EvidenceRetentionDays = days
	}
	if c.S3Endpoint != "" {
		u, e := url.Parse(c.S3Endpoint)
		if e != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") || (u.Scheme != "http" && u.Scheme != "https") {
			return c, fmt.Errorf("S3_ENDPOINT must be an HTTP(S) origin")
		}
		if c.SecureCookies && u.Scheme != "https" {
			return c, fmt.Errorf("production storage requires HTTPS")
		}
		if c.S3Bucket == "" || c.S3AccessKey == "" || c.S3SecretKey == "" {
			return c, fmt.Errorf("S3 bucket and credentials required")
		}
	}
	return c, nil
}
