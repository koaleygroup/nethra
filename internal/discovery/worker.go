package discovery

import (
	"context"
	"log/slog"
)

// Worker publishes observations until ctx is cancelled.
type Worker interface {
	Name() string
	Run(ctx context.Context, pub Publisher) error
}

// Runner starts workers and reads the bus. Handle runs for each accepted
// observation and must return quickly. A nil Handle only drains the bus.
type Runner struct {
	Log     *slog.Logger
	Bus     *Bus
	Workers []Worker
	Handle  func(Observation)
}

// Start launches the drain loop and every worker. Cancel ctx to stop them.
func (r *Runner) Start(ctx context.Context) {
	if r == nil || r.Bus == nil {
		return
	}
	go r.drain(ctx)
	log := r.logger()
	for _, worker := range r.Workers {
		if worker == nil {
			continue
		}
		log.Info("discovery worker started", "worker", worker.Name())
		go func(worker Worker) {
			err := worker.Run(ctx, r.Bus)
			if err != nil && ctx.Err() == nil {
				log.Error("discovery worker stopped", "worker", worker.Name(), "err", err)
			}
		}(worker)
	}
}

func (r *Runner) drain(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case obs, ok := <-r.Bus.C():
			if !ok {
				return
			}
			r.logger().Debug("observation",
				"source", obs.Source,
				"interface", obs.Interface,
				"ip", obs.IP.String(),
				"mac", obs.MAC.String(),
			)
			if r.Handle != nil {
				r.Handle(obs)
			}
		}
	}
}

func (r *Runner) logger() *slog.Logger {
	if r.Log != nil {
		return r.Log
	}
	return slog.Default()
}
