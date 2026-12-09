import { type FormEvent, useEffect, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { authClient } from "@/api/auth";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useAuth } from "@/providers/AuthProvider";

export function ForgotPassword() {
	const { isAuthenticated, user } = useAuth();
	const [email, setEmail] = useState<string | null>(null);
	const [pending, setPending] = useState(false);
	const [sent, setSent] = useState(false);
	const [error, setError] = useState("");
	const address = email ?? user?.email ?? "";

	const submit = async (event: FormEvent<HTMLFormElement>) => {
		event.preventDefault();
		setPending(true);
		setError("");
		try {
			const { response, error } = await authClient.POST(
				"/auth/password/forgot",
				{
					body: { email: address.trim() },
				},
			);
			if (!response.ok) {
				throw new Error(
					typeof error?.message === "string"
						? error.message
						: "Unable to request a reset link.",
				);
			}
			setSent(true);
		} catch (error) {
			setError(
				error instanceof Error
					? error.message
					: "Unable to request a reset link.",
			);
		} finally {
			setPending(false);
		}
	};

	return (
		<Card className="w-full max-w-md">
			<CardHeader>
				<CardTitle>Reset your password</CardTitle>
			</CardHeader>
			<CardContent className="space-y-4">
				{sent ? (
					<p className="text-sm" role="status">
						If this email belongs to an account with a password, you&apos;ll
						receive a reset link shortly.
					</p>
				) : (
					<form className="space-y-4" onSubmit={submit}>
						<div className="space-y-2">
							<Label htmlFor="reset-email">Account email</Label>
							<Input
								autoComplete="email"
								id="reset-email"
								maxLength={255}
								onChange={(event) => setEmail(event.target.value)}
								required
								type="email"
								value={address}
							/>
						</div>
						{error && (
							<p className="text-sm text-destructive" role="alert">
								{error}
							</p>
						)}
						<Button className="w-full" disabled={pending} type="submit">
							{pending ? "Requesting link…" : "Email me a reset link"}
						</Button>
					</form>
				)}
				<Link
					className="inline-block text-sm underline"
					to={isAuthenticated ? "/settings" : "/login"}
				>
					{isAuthenticated ? "Back to settings" : "Back to login"}
				</Link>
			</CardContent>
		</Card>
	);
}

export function ResetPassword() {
	const { clearSession } = useAuth();
	const navigate = useNavigate();
	const [token] = useState(() =>
		new URLSearchParams(window.location.hash.slice(1)).get("token"),
	);
	const [pending, setPending] = useState(false);
	const [error, setError] = useState("");

	useEffect(() => {
		window.history.replaceState(
			window.history.state,
			"",
			window.location.pathname,
		);
	}, []);

	const submit = async (event: FormEvent<HTMLFormElement>) => {
		event.preventDefault();
		if (!token) return;
		const fields = new FormData(event.currentTarget);
		const password = String(fields.get("password"));
		if (password !== fields.get("confirmPassword")) {
			setError("Passwords do not match.");
			return;
		}
		setPending(true);
		setError("");
		try {
			const { response, error } = await authClient.POST(
				"/auth/password/reset",
				{
					body: { password, token },
				},
			);
			if (!response.ok) {
				throw new Error(
					typeof error?.message === "string"
						? error.message
						: "Unable to reset your password.",
				);
			}
			clearSession();
			navigate("/login", { replace: true, state: { passwordReset: true } });
		} catch (error) {
			setError(
				error instanceof Error
					? error.message
					: "Unable to reset your password.",
			);
		} finally {
			setPending(false);
		}
	};

	return (
		<Card className="w-full max-w-md">
			<CardHeader>
				<CardTitle>Choose a new password</CardTitle>
			</CardHeader>
			<CardContent className="space-y-4">
				{token ? (
					<form className="space-y-4" onSubmit={submit}>
						<div className="space-y-2">
							<Label htmlFor="new-password">New password</Label>
							<Input
								autoComplete="new-password"
								id="new-password"
								maxLength={50}
								minLength={6}
								name="password"
								required
								type="password"
							/>
						</div>
						<div className="space-y-2">
							<Label htmlFor="confirm-password">Confirm password</Label>
							<Input
								autoComplete="new-password"
								id="confirm-password"
								name="confirmPassword"
								required
								type="password"
							/>
						</div>
						{error && (
							<p className="text-sm text-destructive" role="alert">
								{error}
							</p>
						)}
						<Button className="w-full" disabled={pending} type="submit">
							{pending ? "Updating password…" : "Update password"}
						</Button>
					</form>
				) : (
					<p className="text-sm text-destructive" role="alert">
						This reset link is invalid or has expired.
					</p>
				)}
				<Link className="inline-block text-sm underline" to="/forgot-password">
					Request a new link
				</Link>
			</CardContent>
		</Card>
	);
}
