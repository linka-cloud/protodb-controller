// Copyright 2026 Linka Cloud  All rights reserved.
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

package controller_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"k8s.io/client-go/util/workqueue"

	"go.linka.cloud/protodb-controller/pkg/controller"
	"go.linka.cloud/protodb-controller/pkg/reconcile"
	"go.linka.cloud/protodb-controller/pkg/source"
)

func TestReconciliationTracing(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	t.Cleanup(func() {
		if err := provider.Shutdown(context.Background()); err != nil {
			t.Error(err)
		}
	})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	ctx, parent := provider.Tracer("test").Start(ctx, "parent")
	defer parent.End()

	const name = "reconciliation-tracing-test"
	skipNameValidation := true
	var attemptSpans []trace.SpanContext
	var attemptIDs []string
	var loggerSpans []trace.SpanContext
	c, err := controller.NewTypedUnmanaged(name, controller.TypedOptions[string]{
		SkipNameValidation: &skipNameValidation,
		TracerProvider:     provider,
		LogConstructor: func(ctx context.Context, req *string) logr.Logger {
			span := trace.SpanContextFromContext(ctx)
			if req == nil {
				if !span.Equal(parent.SpanContext()) {
					t.Errorf("lifecycle logger received span %v, want controller start span", span)
				}
			} else {
				loggerSpans = append(loggerSpans, span)
			}
			return logr.Logger{}
		},
		Reconciler: reconcile.TypedFunc[string](func(ctx context.Context, req string) (reconcile.Result, error) {
			attemptSpans = append(attemptSpans, trace.SpanContextFromContext(ctx))
			attemptIDs = append(attemptIDs, string(controller.ReconcileIDFromContext(ctx)))
			if len(attemptSpans) == 1 {
				return reconcile.Result{RequeueAfter: time.Millisecond}, nil
			}
			cancel()
			return reconcile.Result{}, reconcile.TerminalError(errors.New("reconcile failed"))
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Watch(source.TypedFunc[string](func(_ context.Context, queue workqueue.TypedRateLimitingInterface[string]) error {
		queue.Add("resource")
		return nil
	})); err != nil {
		t.Fatal(err)
	}
	if err := c.Start(ctx); err != nil {
		t.Fatal(err)
	}

	spans := recorder.Ended()
	if len(spans) != 2 || len(attemptSpans) != 2 {
		t.Fatalf("got %d ended spans and %d reconcile attempts, want two each", len(spans), len(attemptSpans))
	}
	if len(loggerSpans) != len(spans) {
		t.Fatalf("got %d reconciliation loggers, want %d", len(loggerSpans), len(spans))
	}
	for i, span := range spans {
		if span.Name() != "controller.reconcile" || !span.Parent().Equal(parent.SpanContext()) {
			t.Errorf("attempt %d has span name %q and parent %v", i+1, span.Name(), span.Parent())
		}
		if !span.SpanContext().Equal(attemptSpans[i]) {
			t.Errorf("attempt %d did not receive its reconcile span", i+1)
		}
		if !span.SpanContext().Equal(loggerSpans[i]) {
			t.Errorf("attempt %d log constructor did not receive its reconcile span", i+1)
		}
		attrs := attribute.NewSet(span.Attributes()...)
		outcome := "requeue_after"
		status := codes.Unset
		if i == 1 {
			outcome = "terminal_error"
			status = codes.Error
			if events := span.Events(); len(events) != 1 || events[0].Name != "exception" {
				t.Errorf("expected a recorded exception, got %v", events)
			}
		}
		for _, want := range []attribute.KeyValue{
			attribute.String("controller.name", name),
			attribute.String("controller.reconcile.id", attemptIDs[i]),
			attribute.String("controller.reconcile.result", outcome),
		} {
			if got, ok := attrs.Value(want.Key); !ok || got != want.Value {
				t.Errorf("attempt %d attribute %s = %v, want %v", i+1, want.Key, got, want.Value)
			}
		}
		if span.Status().Code != status {
			t.Errorf("attempt %d status = %v, want %v", i+1, span.Status().Code, status)
		}
	}
	if attemptIDs[0] == "" || attemptIDs[1] == "" || attemptIDs[0] == attemptIDs[1] {
		t.Errorf("expected distinct reconciliation IDs, got %v", attemptIDs)
	}
}
