package system

import (
	"time"
	"uuid"
)

type Environment struct{}

func New() Environment { return Environment{} }

func (Environment) Now() time.Time { return time.Now() }

func (Environment) After(d time.Duration) <-chan time.Time { return time.After(d) }

func (Environment) NewID() string { return uuid.New().String() }
