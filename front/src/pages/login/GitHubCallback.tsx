import { useEffect, useRef, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { GITHUB_VERIFIER_STORAGE_KEY } from "@/api/auth";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { useAuth } from "@/providers/AuthProvider";

export function GitHubCallback() {
	const { isLoading, loginWithGitHub } = useAuth();
	const navigate = useNavigate();
	const started = useRef(false);
	const [error, setError] = useState("");

	useEffect(() => {
		if (isLoading || started.current) return;
		started.current = true;

		const finish = async () => {
			const params = new URLSearchParams(window.location.hash.slice(1));
			window.history.replaceState(
				window.history.state,
				"",
				window.location.pathname,
			);
			try {
				const verifier = sessionStorage.getItem(GITHUB_VERIFIER_STORAGE_KEY);
				sessionStorage.removeItem(GITHUB_VERIFIER_STORAGE_KEY);
				const code = params.get("code");
				if (params.get("error") === "denied") {
					throw new Error("GitHub sign-in was cancelled.");
				}
				if (!code || !verifier) {
					throw new Error("Restart GitHub sign-in from the login page.");
				}
				await loginWithGitHub(code, verifier);
				navigate("/", { replace: true });
			} catch (error) {
				setError(
					error instanceof Error ? error.message : "GitHub sign-in failed.",
				);
			}
		};
		void finish();
	}, [isLoading, loginWithGitHub, navigate]);

	return (
		<Card className="w-full max-w-md">
			<CardHeader>
				<CardTitle>GitHub sign-in</CardTitle>
			</CardHeader>
			<CardContent>
				{error ? (
					<div className="space-y-4">
						<p className="text-sm text-destructive" role="alert">
							{error}
						</p>
						<Link className="text-sm underline" to="/login">
							Back to login
						</Link>
					</div>
				) : (
					<p className="text-sm text-muted-foreground" role="status">
						Signing in with GitHub…
					</p>
				)}
			</CardContent>
		</Card>
	);
}
