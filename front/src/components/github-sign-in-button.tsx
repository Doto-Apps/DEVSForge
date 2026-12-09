import { Github } from "lucide-react";
import { useState } from "react";
import { beginGitHubLogin } from "@/api/auth";
import { Button } from "@/components/ui/button";
import { useAuth } from "@/providers/AuthProvider";

export function GitHubSignInButton() {
	const { authOptions } = useAuth();
	const [pending, setPending] = useState(false);
	const [error, setError] = useState(false);
	if (!authOptions.github) return null;

	const signIn = async () => {
		setPending(true);
		setError(false);
		try {
			await beginGitHubLogin();
		} catch {
			setError(true);
			setPending(false);
		}
	};

	return (
		<div className="mt-5 space-y-3">
			<div
				aria-hidden="true"
				className="flex items-center gap-3 text-xs text-muted-foreground"
			>
				<span className="h-px flex-1 bg-border" />
				<span>or</span>
				<span className="h-px flex-1 bg-border" />
			</div>
			<Button
				className="w-full"
				disabled={pending}
				onClick={signIn}
				type="button"
				variant="outline"
			>
				<Github aria-hidden="true" />
				{pending ? "Connecting to GitHub…" : "Continue with GitHub"}
			</Button>
			{error && (
				<p className="text-sm text-destructive" role="alert">
					Couldn&apos;t start GitHub sign-in. Try again.
				</p>
			)}
		</div>
	);
}
