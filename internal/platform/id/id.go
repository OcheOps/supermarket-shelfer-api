package id

import "github.com/google/uuid"

func New() uuid.UUID {
	return uuid.New()
}

func NewString() string {
	return uuid.New().String()
}

func Parse(s string) (uuid.UUID, error) {
	return uuid.Parse(s)
}
