import {
	ChevronsRight,
	Pause,
	Play,
	SkipBack,
	SkipForward,
} from "lucide-react";
import { useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import { formatTraceTime } from "@/lib/webAppTrace";

type Props = {
	times: number[];
	cursor: number;
	following: boolean;
	hasEvents: boolean;
	running: boolean;
	onSeek: (time: number) => void;
	onFollow: () => void;
};

export function WebAppTimeline({
	times,
	cursor,
	following,
	hasEvents,
	running,
	onSeek,
	onFollow,
}: Props) {
	const [playing, setPlaying] = useState(false);
	const [speed, setSpeed] = useState(1);
	const end = times.at(-1) ?? 0;
	const firstAtOrAfter = times.findIndex((time) => time >= cursor);
	const previous =
		times[(firstAtOrAfter < 0 ? times.length : firstAtOrAfter) - 1];
	const next = times.find((time) => time > cursor);
	const movable = end > 0;
	const marks = times.filter(
		(_, index) => index % Math.ceil(times.length / 45) === 0,
	);
	const labels = [0];
	if (movable) {
		const spacing = end / 7;
		for (const time of marks) {
			if (time - (labels.at(-1) ?? 0) >= spacing && end - time >= spacing) {
				labels.push(time);
			}
		}
		labels.push(end);
	}

	useEffect(() => {
		if (!playing || next === undefined || following) return;
		const gap = next - cursor;
		const delay = Math.min(1400, Math.max(240, (gap / end) * 9500)) / speed;
		const timer = setTimeout(() => {
			onSeek(next);
			if (next === end) setPlaying(false);
		}, delay);
		return () => clearTimeout(timer);
	}, [cursor, end, following, next, onSeek, playing, speed]);

	const seek = (time: number) => {
		setPlaying(false);
		onSeek(time);
	};

	return (
		<div className="wa-timeline">
			<div className="wa-transport">
				<Button
					aria-label="Previous event time"
					disabled={previous === undefined}
					onClick={() => previous !== undefined && seek(previous)}
					size="icon"
					title="Previous event time"
					variant="outline"
				>
					<SkipBack />
				</Button>
				<Button
					aria-label={playing && !following ? "Pause replay" : "Play replay"}
					className="wa-play"
					disabled={!movable}
					onClick={() => {
						if (playing && !following) {
							setPlaying(false);
							return;
						}
						onSeek(cursor >= end ? 0 : cursor);
						setPlaying(true);
					}}
					size="icon"
					title={playing && !following ? "Pause replay" : "Play replay"}
				>
					{playing && !following ? <Pause /> : <Play />}
				</Button>
				<Button
					aria-label="Next event time"
					disabled={next === undefined}
					onClick={() => next !== undefined && seek(next)}
					size="icon"
					title="Next event time"
					variant="outline"
				>
					<SkipForward />
				</Button>
				<select
					aria-label="Replay speed"
					className="wa-speed"
					disabled={!movable}
					onChange={(event) => setSpeed(Number(event.currentTarget.value))}
					value={speed}
				>
					<option value={0.5}>0.5×</option>
					<option value={1}>1×</option>
					<option value={2}>2×</option>
				</select>
				<Button
					aria-pressed={following}
					className="wa-follow"
					disabled={!hasEvents}
					onClick={() => {
						setPlaying(false);
						onFollow();
					}}
					size="sm"
					variant="outline"
				>
					<ChevronsRight /> {running ? "Follow live" : "Latest"}
				</Button>
			</div>
			<div className="wa-ruler">
				<div aria-hidden="true" className="wa-markers">
					{movable &&
						marks.map((time) => (
							<i key={time} style={{ left: `${(time / end) * 100}%` }} />
						))}
				</div>
				<input
					aria-label="Simulation time"
					aria-valuetext={`t = ${formatTraceTime(cursor)}`}
					disabled={!movable}
					max={end || 1}
					min={0}
					onChange={(event) => seek(Number(event.currentTarget.value))}
					step="any"
					type="range"
					value={cursor}
				/>
				<div className="wa-ruler-labels">
					{labels.map((time) => (
						<span
							key={time}
							style={{ left: `${movable ? (time / end) * 100 : 0}%` }}
						>
							{formatTraceTime(time)}
						</span>
					))}
				</div>
			</div>
		</div>
	);
}
