// Copyright 2025 Linka Cloud  All rights reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package controller

import (
	"context"
	"errors"
	"fmt"

	"github.com/go-logr/logr"
	"go.linka.cloud/grpc-toolkit/logger"
	"google.golang.org/protobuf/proto"

	"go.linka.cloud/protodb-controller/pkg/controller"
)

type Message[T any] interface {
	proto.Message
	*T
}

type Key[T any, K comparable] interface {
	Key(m T) K
}

type KeyFunc[T any, K comparable] func(m T) K

func (fn KeyFunc[T, K]) Key(m T) K {
	return fn(m)
}

type Controller interface {
	Start(ctx context.Context) error
	Sync()
}

type ctrl[T any, PT Message[T], K comparable] struct {
	c controller.TypedController[K]
	s *src[T, PT, K]
}

func New[T any, PT Message[T], K comparable](name string, rw ReadWatcher[T, PT], fn Key[PT, K], options Options[K]) (Controller, error) {
	var z PT
	t := z.ProtoReflect().Descriptor().FullName()
	if rw == nil {
		return nil, errors.New("rw is required")
	}
	if fn == nil {
		return nil, errors.New("fn is required")
	}
	if options.LogConstructor == nil {
		options.LogConstructor = func(_ context.Context, in *K) logr.Logger {
			log := logger.StandardLogger().Logr().WithValues("controller", name)
			if in != nil {
				log = log.WithValues("key", fmt.Sprintf("%s/%v", t, *in))
			}
			return log
		}
	}
	c, err := controller.NewTypedUnmanaged[K](name, options)
	if err != nil {
		return nil, err
	}
	return &ctrl[T, PT, K]{s: newSrc[T, PT, K](rw, fn.Key), c: c}, nil
}

func (c *ctrl[T, PT, K]) Start(ctx context.Context) error {
	if err := c.c.Watch(c.s); err != nil {
		return err
	}
	return c.c.Start(ctx)
}

func (c *ctrl[T, PT, K]) Sync() {
	c.s.Sync()
}
