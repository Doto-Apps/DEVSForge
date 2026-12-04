import { Activity, CircleAlert, Clock3, Play, Settings2 } from "lucide-react";
import { useCallback, useId, useMemo, useState } from "react";
import { useQuery } from "@/api/client";
import type { components } from "@/api/v1";
import { Alert } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import {
	type SimulationInstanceOverride,
	useStartSimulation,
} from "@/hooks/useSimulation";
import {
	formatTraceTime,
	formatTraceValue,
	getWebAppTrace,
	getWidgetValue,
	inspectWebAppTrace,
	type ObservedOutput,
} from "@/lib/webAppTrace";
import { WebAppTimeline } from "./WebAppTimeline";
import "./webapp-dashboard.css";

type WebAppContract = components["schemas"]["json.WebAppContract"];
type WebAppUISchema = components["schemas"]["json.WebAppUISchema"];
type Widget = components["schemas"]["json.WebAppWidget"];
type Parameter = components["schemas"]["json.WebAppParameterBinding"];
type Draft = string | boolean;

const noOutputs: NonNullable<WebAppContract["outputPortBindings"]> = [];
const noParameters: Parameter[] = [];

function getOverrides(
	parameters: Parameter[],
	drafts: Record<string, Draft>,
): SimulationInstanceOverride[] {
	const overrides = new Map<
		string,
		SimulationInstanceOverride["overrideParams"]
	>();
	for (const {
		bindingKey,
		instanceModelId,
		name,
		type,
		defaultValue,
	} of parameters) {
		if (
			!bindingKey ||
			!instanceModelId ||
			!name ||
			!Object.hasOwn(drafts, bindingKey)
		)
			continue;
		const draft = drafts[bindingKey];
		let value: unknown = draft;
		if (type === "int" || type === "float") {
			value = Number(draft);
			if (
				typeof draft !== "string" ||
				!draft.trim() ||
				!Number.isFinite(value) ||
				(type === "int" && !Number.isSafeInteger(value))
			) {
				throw new Error(
					`${name} needs a valid ${type === "int" ? "integer" : "number"}.`,
				);
			}
		}
		if (type === "object") {
			try {
				value = JSON.parse(String(draft));
			} catch {
				throw new Error(`${name} needs valid JSON.`);
			}
		}
		if (Object.is(value, defaultValue)) continue;
		const fields = overrides.get(instanceModelId) ?? [];
		fields.push({ name, value });
		overrides.set(instanceModelId, fields);
	}
	return [...overrides].map(([instanceModelId, overrideParams]) => ({
		instanceModelId,
		overrideParams,
	}));
}

function ParameterField({
	binding,
	draft,
	disabled,
	onChange,
}: {
	binding: Parameter;
	draft?: Draft;
	disabled: boolean;
	onChange: (draft: Draft) => void;
}) {
	const inputId = useId();
	const { name, modelName, type, defaultValue, description } = binding;
	const input =
		draft ??
		(type === "object"
			? JSON.stringify(defaultValue, null, 2)
			: defaultValue) ??
		"";
	return (
		<label className="wa-field" htmlFor={inputId}>
			<span>
				<strong>{name}</strong>
				<small>{modelName}</small>
			</span>
			{type === "bool" ? (
				<input
					checked={input === true}
					className="wa-switch"
					disabled={disabled}
					id={inputId}
					onChange={(event) => onChange(event.currentTarget.checked)}
					type="checkbox"
				/>
			) : type === "object" ? (
				<Textarea
					className="wa-json"
					disabled={disabled}
					id={inputId}
					onChange={(event) => onChange(event.currentTarget.value)}
					rows={3}
					value={String(input)}
				/>
			) : (
				<Input
					disabled={disabled}
					id={inputId}
					onChange={(event) => onChange(event.currentTarget.value)}
					step={type === "int" ? 1 : "any"}
					type={type === "int" || type === "float" ? "number" : "text"}
					value={String(input)}
				/>
			)}
			{description && <span className="wa-help">{description}</span>}
		</label>
	);
}

function DashboardWidget({
	widget,
	output,
	cursor,
}: {
	widget: Widget;
	output?: ObservedOutput;
	cursor: number;
}) {
	const { title, kind, valuePath, activeValue, unit } = widget;
	const observed = getWidgetValue(output?.latest.value, valuePath);
	const matchable = ["string", "boolean", "number"].includes(typeof observed);
	const available = output !== undefined && (!activeValue || matchable);
	const on =
		output !== undefined &&
		(activeValue
			? matchable && String(observed) === activeValue
			: output.latest.time === cursor);
	return (
		<article className="wa-widget">
			<span className="wa-widget-title">{title}</span>
			{kind === "status-light" ? (
				<div className="wa-signal">
					<span aria-hidden="true" className="wa-lamp" data-on={on} />
					<strong>{available ? (on ? "On" : "Off") : "Awaiting signal"}</strong>
				</div>
			) : (
				<div className="wa-widget-value">
					{kind === "event-count"
						? (output?.count ?? 0)
						: formatTraceValue(observed)}
					{unit && observed !== undefined && <small>{unit}</small>}
				</div>
			)}
			{output && (
				<small>Last output at t = {formatTraceTime(output.latest.time)}</small>
			)}
		</article>
	);
}

export function WebAppDashboard({
	modelId,
	name,
	description,
	contract,
	schema,
	visibility,
}: {
	modelId: string;
	name: string;
	description?: string;
	contract: WebAppContract;
	schema?: WebAppUISchema | null;
	visibility?: "Public" | "Private" | "Preview";
}) {
	const { events, simulation, error, isLoading, isPolling, startSimulation } =
		useStartSimulation();
	const { data: manifestResponse, error: manifestError } = useQuery(
		"/simulation/{simId}/manifest",
		simulation?.id && simulation.modelId === modelId
			? { params: { path: { simId: simulation.id } } }
			: null,
	);
	const manifest = manifestResponse?.manifest;
	const trace = useMemo(() => getWebAppTrace(events), [events]);
	const outputs = contract.outputPortBindings ?? noOutputs;
	const parameters = contract.parameterBindings ?? noParameters;
	const inputs = contract.inputPortBindings ?? [];
	const [maxTime, setMaxTime] = useState("100");
	const horizonId = useId();
	const [drafts, setDrafts] = useState<Record<string, Draft>>({});
	const [validationError, setValidationError] = useState<string | null>(null);
	const [selectedTime, setSelectedTime] = useState<number | null>(null);
	const end = trace.times.at(-1) ?? 0;
	const cursor = selectedTime ?? end;
	const seek = useCallback((time: number) => setSelectedTime(time), []);
	const follow = useCallback(() => setSelectedTime(null), []);
	const running = isLoading || (!error && isPolling);
	const status = running
		? "Running"
		: simulation?.status === "completed"
			? "Completed"
			: error || simulation?.status === "failed"
				? "Failed"
				: "Ready";
	const state = useMemo(
		() => inspectWebAppTrace(trace.entries, cursor, outputs, manifest),
		[trace, cursor, outputs, manifest],
	);
	const modelById = useMemo(
		() => new Map(manifest?.models?.map((runner) => [runner.id, runner])),
		[manifest],
	);
	const onlyColumns = schema?.layout === "single-column";
	const presentation = schema?.presentation;
	const widgets =
		presentation?.widgets ??
		outputs.slice(0, 4).map((output) => ({
			bindingKey: output.bindingKey,
			id: output.bindingKey,
			kind: "value",
			title: output.name,
		}));
	const sections = schema?.sections ?? [];
	const runSection = sections.find(({ kind }) => kind === "run");
	const paramSection = sections.find(({ kind }) => kind === "parameters");
	const inputSection = sections.find(({ kind }) => kind === "inputs");
	const outputSection = sections.find(({ kind }) => kind === "outputs");

	const handleStart = async () => {
		try {
			const horizon = maxTime.trim() === "" ? 0 : Number(maxTime);
			if (!Number.isFinite(horizon) || horizon < 0)
				throw new Error(
					"Simulation horizon must be zero or a positive number.",
				);
			const overrides = getOverrides(parameters, drafts);
			setValidationError(null);
			follow();
			await startSimulation(modelId, horizon, overrides);
		} catch (error) {
			setValidationError(
				error instanceof Error
					? error.message
					: "Could not start the simulation.",
			);
		}
	};

	const displayName = (id: string) =>
		modelById.get(id)?.name || id.split("/").at(-1) || id;

	return (
		<div className="wa-dashboard" data-theme={presentation?.theme ?? "ocean"}>
			<header className="wa-banner">
				<div className="wa-banner-copy">
					<div className="wa-banner-meta">
						<Activity size={17} /> {contract.modelName ?? name}
						{visibility && <span>{visibility}</span>}
					</div>
					<h1>{presentation?.headline || name}</h1>
					{description && <p>{description}</p>}
				</div>
				<div className="wa-banner-actions">
					<span className="wa-run-status" data-status={status} role="status">
						{status}
					</span>
					<Button
						className="wa-run"
						disabled={running}
						onClick={() => void handleStart()}
					>
						<Play size={16} /> {schema?.runButtonLabel || "Run simulation"}
					</Button>
				</div>
			</header>
			{(validationError || error || manifestError) && (
				<Alert className="wa-alert" role="alert" variant="destructive">
					<CircleAlert />{" "}
					{validationError ||
						error ||
						"The simulation manifest could not be loaded."}
				</Alert>
			)}
			<div
				className="wa-workspace"
				data-layout={onlyColumns ? "single" : "split"}
			>
				<aside className="wa-sidebar">
					<section className="wa-card wa-settings">
						<header>
							<Settings2 size={17} />
							<h2>{paramSection?.title || "Run settings"}</h2>
						</header>
						<label className="wa-field" htmlFor={horizonId}>
							<span>
								<strong>Simulation horizon</strong>
								<small>0 = unlimited</small>
							</span>
							<Input
								disabled={running}
								id={horizonId}
								min={0}
								onChange={(event) => setMaxTime(event.currentTarget.value)}
								step="any"
								type="number"
								value={maxTime}
							/>
						</label>
						{parameters.map(
							(binding) =>
								binding.bindingKey && (
									<ParameterField
										binding={binding}
										disabled={running}
										draft={drafts[binding.bindingKey]}
										key={binding.bindingKey}
										onChange={(value) =>
											setDrafts((current) => ({
												...current,
												[binding.bindingKey as string]: value,
											}))
										}
									/>
								),
						)}
					</section>
					{inputs.length > 0 && (
						<section className="wa-card wa-ports">
							<header>
								<h2>{inputSection?.title || "Input ports"}</h2>
							</header>
							<p>Model input interface</p>
							<div className="wa-port-list">
								{inputs.map(({ bindingKey, name }) => (
									<Badge key={bindingKey} variant="outline">
										{name}
									</Badge>
								))}
							</div>
						</section>
					)}
				</aside>
				<div className="wa-content">
					<section className="wa-card wa-clock">
						<header>
							<div>
								<h2>{runSection?.title || "Simulation timeline"}</h2>
								<p>
									{runSection?.description || "Review the run in logical time."}
								</p>
							</div>
							<div className="wa-time">
								<Clock3 size={15} />
								<output aria-label="Current time">
									t = {formatTraceTime(cursor)}
								</output>
							</div>
						</header>
						<WebAppTimeline
							cursor={cursor}
							following={selectedTime === null}
							hasEvents={events.length > 0}
							key={simulation?.id ?? "initial"}
							onFollow={follow}
							onSeek={seek}
							running={running}
							times={trace.times}
						/>
					</section>
					{widgets.length > 0 && (
						<div className="wa-widgets">
							{widgets.map((widget) => (
								<DashboardWidget
									cursor={cursor}
									key={widget.id}
									output={
										widget.bindingKey
											? state.observed.get(widget.bindingKey)
											: undefined
									}
									widget={widget}
								/>
							))}
						</div>
					)}
					<div className="wa-inspection">
						<section className="wa-card">
							<header>
								<h2>Runner state</h2>
							</header>
							{state.runnerIds.length === 0 ? (
								<p className="wa-empty">
									Run the model to inspect its runners.
								</p>
							) : (
								<ul className="wa-state-list">
									{state.runnerIds.map((id) => {
										const schedule = state.schedules.get(id);
										const snapshot = state.snapshots.get(id);
										const model = modelById.get(id);
										return (
											<li key={id}>
												<div>
													<strong>{displayName(id)}</strong>
													{model?.integrationId && (
														<small>{model.integrationId}</small>
													)}
												</div>
												<div className="wa-state-value">
													<span data-active={schedule?.next != null}>
														{schedule
															? schedule.next === null
																? "Passive"
																: "Scheduled"
															: "Awaiting state"}
													</span>
													{schedule?.next != null && (
														<small>
															Next t = {formatTraceTime(schedule.next)}
														</small>
													)}
													{schedule?.kind === "transition" && (
														<small>
															Transition at t = {formatTraceTime(schedule.time)}
														</small>
													)}
												</div>
												{snapshot !== undefined && (
													<pre>{formatTraceValue(snapshot)}</pre>
												)}
											</li>
										);
									})}
								</ul>
							)}
						</section>
						<section className="wa-card">
							<header>
								<h2>Events up to t = {formatTraceTime(cursor)}</h2>
								<Badge variant="outline">{state.eventCount}</Badge>
							</header>
							{state.latestEvents.length === 0 ? (
								<p className="wa-empty">
									Inputs, outputs and transitions will appear here.
								</p>
							) : (
								<ul className="wa-event-list">
									{state.latestEvents.map((event) => (
										<li key={event.id}>
											<time>{formatTraceTime(event.time)}</time>
											<div>
												<span className="wa-event-kind" data-kind={event.kind}>
													{event.kind}
												</span>
												<strong>{displayName(event.runner)}</strong>
												{"port" in event && (
													<small>
														{event.port} · {formatTraceValue(event.value)}
													</small>
												)}
												{event.kind === "error" && (
													<small>{formatTraceValue(event.value)}</small>
												)}
											</div>
										</li>
									))}
								</ul>
							)}
						</section>
					</div>
					{outputs.length > 0 && (
						<section className="wa-card wa-ports">
							<header>
								<h2>{outputSection?.title || "Output ports"}</h2>
							</header>
							<dl className="wa-output-list">
								{outputs.map(({ bindingKey, name }) => {
									const latest =
										bindingKey && state.observed.get(bindingKey)?.latest;
									return (
										<div key={bindingKey}>
											<dt>{name}</dt>
											<dd>{latest ? formatTraceValue(latest.value) : "—"}</dd>
										</div>
									);
								})}
							</dl>
						</section>
					)}
				</div>
			</div>
		</div>
	);
}
