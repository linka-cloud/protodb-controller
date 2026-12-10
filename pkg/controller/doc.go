/*
Copyright 2018 The Kubernetes Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

// Package controller runs typed reconcilers.
//
// Each reconciliation creates a controller.reconcile span under the span in its
// context, if present. The reconciler receives the new span in its context, so
// instrumented calls made by the reconciler can join the same trace.
//
// Applications can configure an OpenTelemetry SDK and exporter through the
// global tracer provider or set TracerProvider in [TypedOptions].
package controller
