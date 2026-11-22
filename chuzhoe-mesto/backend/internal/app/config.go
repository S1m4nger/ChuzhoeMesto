package app

import (
	"fmt"
	"net/url"
	"os"
)

type Config struct {
	DatabaseURL, WebOrigin, HTTPAddr string
	SecureCookies                    bool
}

func LoadConfig() (Config, error) {
	c := Config{DatabaseURL: os.Getenv("DATABASE_URL"), WebOrigin: os.Getenv("WEB_ORIGIN"), HTTPAddr: os.Getenv("HTTP_ADDR")}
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
	return c, nil
}
