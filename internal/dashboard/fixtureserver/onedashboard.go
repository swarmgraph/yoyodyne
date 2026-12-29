package main

import (
	"context"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/dashboard"
	"github.com/mason-bryant/yoyodyne/internal/director"
	"github.com/mason-bryant/yoyodyne/internal/machinedash"
)

// oneFactory is the one factory the sample one dashboard covers.
const oneFactory = "yoyodyne"

// sampleFactory answers where that factory's dashboard serves the one
// dashboard, in place of the factory's own command.
type sampleFactory struct{ address machinedash.Address }

func (f sampleFactory) Covers(_ context.Context, id string) (bool, error) {
	return id == oneFactory, nil
}

func (f sampleFactory) Address(_ context.Context, id string) (machinedash.Address, error) {
	if id != oneFactory {
		return machinedash.Address{}, machinedash.ErrNotCovered
	}
	return f.address, nil
}

// throughTheOneDashboard has the factory's dashboard serve the one dashboard,
// and starts listening a one dashboard that covers it, answering that
// dashboard's address and the token it takes.
func throughTheOneDashboard(factory *dashboard.Server) (*machinedash.Server, string, string, error) {
	port, secret, err := factory.ListenMachine()
	if err != nil {
		return nil, "", "", err
	}
	token, err := dashboard.NewToken()
	if err != nil {
		return nil, "", "", err
	}
	server, err := machinedash.New(
		func(context.Context) (director.Report, error) {
			return director.Report{Factories: []director.Factory{{ID: oneFactory, State: director.Working, StateSays: "Working", ReadAt: time.Now()}}}, nil
		},
		func(context.Context) (director.DocumentsReport, error) { return director.DocumentsReport{}, nil },
		token, nil)
	if err != nil {
		return nil, "", "", err
	}
	server.Reach(sampleFactory{machinedash.Address{Serving: true, Port: port, Secret: secret}})
	url, err := server.Listen(machinedash.DefaultBind, 0)
	return server, url, token, err
}
