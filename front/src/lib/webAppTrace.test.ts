import { expect, test } from "vitest";
import {
	getWebAppTrace,
	getWidgetValue,
	inspectWebAppTrace,
} from "./webAppTrace";

test("replay uses the scheduled output time and the manifest route", () => {
	const trace = getWebAppTrace([
		{
			message: {
				eventTime: 0,
				messageType: "NextInternalTimeReport",
				nextInternalTime: 5,
				senderId: "gate",
			},
		},
		{
			message: {
				eventTime: 0,
				messageType: "OutputReport",
				nextInternalTime: 2,
				payload: { outputs: [{ portName: "out", value: { opened: false } }] },
				senderId: "other",
			},
		},
		{
			message: {
				eventTime: 0,
				messageType: "OutputReport",
				nextInternalTime: 5,
				payload: { outputs: [{ portName: "out", value: { opened: true } }] },
				senderId: "gate",
			},
		},
		{
			message: {
				eventTime: 5,
				messageType: "TransitionComplete",
				nextInternalTime: Number.MAX_VALUE,
				senderId: "gate",
			},
		},
		{
			message: {
				eventTime: Number.MAX_VALUE,
				messageType: "SimulationTerminate",
			},
		},
	]);
	const outputs = [{ bindingKey: "root::out::gate", portId: "gate-port" }];
	const manifest = {
		outputSources: [
			{ portId: "gate-port", source: { id: "gate", port: "out" } },
		],
	};
	const before = inspectWebAppTrace(trace.entries, 4, outputs, manifest);
	const after = inspectWebAppTrace(trace.entries, 5, outputs, manifest);
	expect(trace.times).toEqual([0, 2, 5]);
	expect(before.observed.size).toBe(0);
	expect(before.schedules.get("gate")?.next).toBe(5);
	expect(after.schedules.get("gate")?.next).toBeNull();
	expect(after.observed.get("root::out::gate")?.count).toBe(1);
	expect(
		getWidgetValue(
			after.observed.get("root::out::gate")?.latest.value,
			"opened",
		),
	).toBe(true);
});
