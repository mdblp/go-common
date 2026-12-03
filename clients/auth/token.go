package auth

import (
	"errors"

	"github.com/golang-jwt/jwt/v4"
)

type TokenData struct {
	IsServer     bool   `json:"isserver"`
	UserId       string `json:"userid"`
	Email        string `json:"email"`
	Name         string `json:"name"`
	Role         string `json:"role"`
	DurationSecs int64  `json:"-"`
	Audience     string `json:"audience"`
}

const (
	TP_SESSION_TOKEN = "x-tidepool-session-token"
)

func unpackSessionTokenAndVerify(id string, secret string) (*TokenData, error) {
	if id == "" {
		return nil, errors.New("SessionToken: userId not set")
	}

	jwtToken, err := jwt.Parse(id, func(t *jwt.Token) (interface{}, error) { return []byte(secret), nil })
	if err != nil {
		return nil, err
	}
	if !jwtToken.Valid {
		return nil, errors.New("SessionToken: is invalid")
	}

	claims := jwtToken.Claims.(jwt.MapClaims)
	isServer := claims["svr"] == "yes"
	durationSecs, ok := claims["dur"].(int64)
	if !ok {
		durationSecs = int64(claims["dur"].(float64))
	}
	userId := claims["usr"].(string)

	email, ok := claims["email"].(string)
	if !ok {
		email = ""
	}
	name, ok := claims["name"].(string)
	if !ok {
		name = email
	}
	role, ok := claims["role"].(string)
	if !ok {
		role = ""
	}

	return &TokenData{
		IsServer:     isServer,
		DurationSecs: durationSecs,
		UserId:       userId,
		Email:        email,
		Name:         name,
		Role:         role,
	}, nil
}
