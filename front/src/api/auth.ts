import createClient from "openapi-fetch";
import type { paths } from "@/api/v1";

export const authClient = createClient<paths>({ baseUrl: window.API_URL });

export const GITHUB_VERIFIER_STORAGE_KEY = "githubCodeVerifier";

function encodeBase64Url(bytes: Uint8Array) {
	return btoa(String.fromCharCode(...bytes))
		.replaceAll("+", "-")
		.replaceAll("/", "_")
		.replace(/=+$/, "");
}

export async function beginGitHubLogin() {
	const verifier = encodeBase64Url(crypto.getRandomValues(new Uint8Array(32)));
	const hash = await crypto.subtle.digest(
		"SHA-256",
		new TextEncoder().encode(verifier),
	);
	const url = new URL(
		`${window.API_URL.replace(/\/+$/, "")}/auth/github`,
		window.location.origin,
	);
	url.searchParams.set("code_challenge", encodeBase64Url(new Uint8Array(hash)));
	sessionStorage.setItem(GITHUB_VERIFIER_STORAGE_KEY, verifier);
	window.location.assign(url);
}
