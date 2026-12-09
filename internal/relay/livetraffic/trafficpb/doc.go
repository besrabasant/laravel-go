// SPDX-License-Identifier: MIT
// Version: 1.0.0

// Package trafficpb holds the protobuf messages of the live traffic actors;
// GoAkt delivers only protobuf messages. Regenerate after editing
// traffic.proto with `go generate ./internal/relay/livetraffic/trafficpb`.
package trafficpb

//go:generate protoc --go_out=../../../.. --go_opt=module=app -I ../../../.. internal/relay/livetraffic/trafficpb/traffic.proto
