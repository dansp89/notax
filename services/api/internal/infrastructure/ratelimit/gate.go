package ratelimit

import (
	"context"
	"sync"
)

// Gate limita quantas operações pesadas rodam juntas, no total e por pessoa. Quem
// espera não ocupa uma conexão do banco.
type Gate struct {
	all  chan struct{}
	each int

	mu    sync.Mutex
	users map[string]*turn
}

type turn struct {
	slots chan struct{}
	using int
}

func NewGate(all, each int) *Gate {
	return &Gate{all: make(chan struct{}, all), each: each, users: map[string]*turn{}}
}

// Enter aguarda uma vaga. Sem erro, leave precisa ser chamada.
func (g *Gate) Enter(ctx context.Context, user string) (leave func(), err error) {
	g.mu.Lock()
	t := g.users[user]
	if t == nil {
		t = &turn{slots: make(chan struct{}, g.each)}
		g.users[user] = t
	}
	t.using++
	g.mu.Unlock()
	forget := func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		if t.using--; t.using == 0 {
			delete(g.users, user)
		}
	}
	select {
	case t.slots <- struct{}{}:
	case <-ctx.Done():
		forget()
		return nil, ctx.Err()
	}
	select {
	case g.all <- struct{}{}:
	case <-ctx.Done():
		<-t.slots
		forget()
		return nil, ctx.Err()
	}
	return func() {
		<-g.all
		<-t.slots
		forget()
	}, nil
}
