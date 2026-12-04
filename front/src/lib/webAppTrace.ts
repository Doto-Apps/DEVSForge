import type { components } from "@/api/v1";
import {
	getKafkaMessageEventTime,
	type SimulationEventResponse,
} from "@/types/simulation-events";

export type RunManifest = components["schemas"]["shared.RunnableManifest"];
export type OutputBinding = components["schemas"]["json.WebAppPortBinding"];

type TracePortEvent = {
	kind: "input" | "output";
	port: string;
	value: unknown;
};
type TraceSchedule = {
	kind: "schedule" | "transition";
	next: number | null;
};
type TraceData =
	| TracePortEvent
	| TraceSchedule
	| {
			kind: "snapshot" | "error";
			value: unknown;
	  };
export type WebAppTraceEvent = TraceData & {
	id: string;
	time: number;
	runner: string;
};

function logicalTime(value: number | null | undefined): number | null {
	return value != null &&
		Number.isFinite(value) &&
		value >= 0 &&
		value < Number.MAX_VALUE
		? value
		: null;
}

export function getWebAppTrace(events: SimulationEventResponse[]) {
	const trace: WebAppTraceEvent[] = [];

	for (const { id, message } of events) {
		if (!message) continue;
		// At output time the runner's eventTime still points to its previous
		// transition. nextInternalTime is the instant requested by the coordinator.
		const previousTime = logicalTime(getKafkaMessageEventTime(message));
		const time =
			message.messageType === "OutputReport"
				? (logicalTime(message.nextInternalTime) ?? previousTime)
				: previousTime;
		if (time === null) continue;

		const base = { id: id ?? message.messageId ?? String(trace.length), time };
		const sender = message.senderId ?? "Coordinator";
		switch (message.messageType) {
			case "ExecuteTransition":
				for (const [index, port] of (message.payload.inputs ?? []).entries()) {
					trace.push({
						...base,
						id: `${base.id}-${index}`,
						kind: "input",
						port: port.portName,
						runner: message.receiverId ?? "Unknown runner",
						value: port.value,
					});
				}
				break;
			case "OutputReport":
				for (const [index, port] of (message.payload.outputs ?? []).entries()) {
					trace.push({
						...base,
						id: `${base.id}-${index}`,
						kind: "output",
						port: port.portName,
						runner: sender,
						value: port.value,
					});
				}
				break;
			case "NextInternalTimeReport":
			case "TransitionComplete":
				trace.push({
					...base,
					kind:
						message.messageType === "TransitionComplete"
							? "transition"
							: "schedule",
					next: logicalTime(message.nextInternalTime),
					runner: sender,
				});
				break;
			case "MonitoringMessage":
				if (message.payload.category === "stateSnapshot") {
					trace.push({
						...base,
						kind: "snapshot",
						runner: sender,
						value: message.payload.values,
					});
				}
				break;
			case "ErrorReport":
				trace.push({
					...base,
					kind: "error",
					runner: sender,
					value: message.payload.message,
				});
				break;
		}
	}
	trace.sort((a, b) => a.time - b.time);
	return {
		entries: trace,
		times: [...new Set([0, ...trace.map(({ time }) => time)])],
	};
}

export type ObservedOutput = {
	count: number;
	latest: WebAppTraceEvent & TracePortEvent;
};

export function inspectWebAppTrace(
	entries: WebAppTraceEvent[],
	cursor: number,
	outputs: OutputBinding[],
	manifest?: RunManifest,
) {
	const bindingsByPort = new Map(
		outputs.map((binding) => [binding.portId, binding.bindingKey]),
	);
	const rootsBySource = new Map<string, Set<string>>();
	for (const { source, portId } of manifest?.outputSources ?? []) {
		const binding = bindingsByPort.get(portId);
		if (!source?.id || !source.port || !binding) continue;
		const key = JSON.stringify([source.id, source.port]);
		const roots = rootsBySource.get(key) ?? new Set<string>();
		roots.add(binding);
		rootsBySource.set(key, roots);
	}

	const observed = new Map<string, ObservedOutput>();
	const schedules = new Map<string, WebAppTraceEvent & TraceSchedule>();
	const snapshots = new Map<string, unknown>();
	const runnerIds = new Set((manifest?.models ?? []).map(({ id }) => id));
	const latestEvents: WebAppTraceEvent[] = [];
	let eventCount = 0;
	for (const event of entries) {
		if (event.time > cursor) break;
		if (event.kind === "schedule" || event.kind === "transition") {
			schedules.set(event.runner, { ...event, next: event.next });
			runnerIds.add(event.runner);
		}
		if (event.kind === "snapshot") snapshots.set(event.runner, event.value);
		if (event.kind === "output") {
			for (const key of rootsBySource.get(
				JSON.stringify([event.runner, event.port]),
			) ?? []) {
				observed.set(key, {
					count: (observed.get(key)?.count ?? 0) + 1,
					latest: { ...event, port: event.port },
				});
			}
		}
		if (event.kind !== "schedule") {
			eventCount++;
			latestEvents.push(event);
			if (latestEvents.length > 10) latestEvents.shift();
		}
	}
	return {
		eventCount,
		latestEvents: latestEvents.reverse(),
		observed,
		runnerIds: [...runnerIds],
		schedules,
		snapshots,
	};
}

export function getWidgetValue(value: unknown, path = ""): unknown {
	if (!path) return value;
	return path.split(".").reduce<unknown>((current, key) => {
		if (
			current == null ||
			typeof current !== "object" ||
			!Object.hasOwn(current, key)
		)
			return undefined;
		return (current as Record<string, unknown>)[key];
	}, value);
}

export function formatTraceTime(time: number) {
	return new Intl.NumberFormat("en", {
		maximumSignificantDigits: 9,
		useGrouping: false,
	}).format(time);
}

export function formatTraceValue(value: unknown): string {
	if (value === undefined) return "—";
	return typeof value === "string" ? value : JSON.stringify(value);
}
