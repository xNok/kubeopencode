// Copyright Contributors to the KubeOpenCode project

package controller

import (
	"github.com/prometheus/client_golang/prometheus"
	"sigs.k8s.io/controller-runtime/pkg/metrics"

	kubeopenv1alpha1 "github.com/kubeopencode/kubeopencode/api/v1alpha1"
)

var (
	// TasksTotal is a gauge tracking the number of tasks by namespace and phase.
	TasksTotal = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "kubeopencode_tasks_total",
			Help: "Number of tasks by namespace and phase",
		},
		[]string{"namespace", "phase"},
	)

	// TaskDurationSeconds is a histogram tracking task execution duration in seconds.
	TaskDurationSeconds = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "kubeopencode_task_duration_seconds",
			Help:    "Duration of task execution in seconds",
			Buckets: prometheus.ExponentialBuckets(10, 2, 10), // 10s, 20s, 40s, ... ~2.8h
		},
		[]string{"namespace", "agent"},
	)

	// AgentCapacity is a gauge tracking remaining capacity per agent.
	AgentCapacity = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "kubeopencode_agent_capacity",
			Help: "Remaining concurrent task capacity per agent (maxConcurrentTasks - running)",
		},
		[]string{"agent", "namespace"},
	)

	// AgentQueueLength is a gauge tracking the number of queued tasks per agent.
	AgentQueueLength = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "kubeopencode_agent_queue_length",
			Help: "Number of queued tasks per agent",
		},
		[]string{"agent", "namespace"},
	)

	// TaskCostDollarsTotal is a counter tracking cumulative LLM cost in USD across completed tasks.
	TaskCostDollarsTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "kubeopencode_task_cost_dollars_total",
			Help: "Total LLM cost in USD across completed tasks",
		},
		[]string{"namespace", "agent"},
	)

	// TaskTokensTotal is a counter tracking cumulative LLM tokens consumed across completed tasks.
	TaskTokensTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "kubeopencode_task_tokens_total",
			Help: "Total LLM tokens consumed across completed tasks by token type (input, output, reasoning, cache)",
		},
		[]string{"namespace", "agent", "type"},
	)
)

func init() {
	metrics.Registry.MustRegister(
		TasksTotal,
		TaskDurationSeconds,
		AgentCapacity,
		AgentQueueLength,
		TaskCostDollarsTotal,
		TaskTokensTotal,
	)
}

// recordTaskTelemetryMetrics increments cost and token Prometheus counters for a completed task.
func recordTaskTelemetryMetrics(namespace, agent string, cost float64, tokens *kubeopenv1alpha1.TokenUsage) {
	if cost > 0 {
		TaskCostDollarsTotal.WithLabelValues(namespace, agent).Add(cost)
	}
	if tokens == nil {
		return
	}
	tokenEntries := []struct {
		tokenType string
		val       int64
	}{
		{"input", tokens.Input},
		{"output", tokens.Output},
		{"reasoning", tokens.Reasoning},
		{"cache", tokens.Cache},
	}
	for _, entry := range tokenEntries {
		if entry.val > 0 {
			TaskTokensTotal.WithLabelValues(namespace, agent, entry.tokenType).Add(float64(entry.val))
		}
	}
}
