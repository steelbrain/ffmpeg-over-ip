package main

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"slices"
	"time"

	"github.com/steelbrain/ffmpeg-over-ip/internal/config"
)

func dialWithFailover(ctx context.Context, addrs []string) (net.Conn, string, error) {
	return dialWithFailoverTimeout(ctx, addrs, config.DefaultDialTimeout)
}

func dialWithFailoverTimeout(ctx context.Context, addrs []string, timeout time.Duration) (net.Conn, string, error) {
	if len(addrs) == 0 {
		return nil, "", errors.New("no server address configured")
	}
	if timeout <= 0 {
		timeout = config.DefaultDialTimeout
	}

	shuffled := slices.Clone(addrs)
	rand.Shuffle(len(shuffled), func(i, j int) {
		shuffled[i], shuffled[j] = shuffled[j], shuffled[i]
	})

	d := net.Dialer{Timeout: timeout}
	var errs []error
	for _, addr := range shuffled {
		if err := ctx.Err(); err != nil {
			return nil, "", err
		}
		network, target := config.ParseAddress(addr)
		conn, err := d.DialContext(ctx, network, target)
		if err == nil {
			return conn, addr, nil
		}
		errs = append(errs, fmt.Errorf("%s: %w", addr, err))
	}
	return nil, "", errors.Join(errs...)
}
