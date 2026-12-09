import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { Link, useLocation } from "react-router-dom";
import { z } from "zod";
import { GitHubSignInButton } from "@/components/github-sign-in-button";
import { Button } from "@/components/ui/button";
import {
	Card,
	CardContent,
	CardDescription,
	CardHeader,
	CardTitle,
} from "@/components/ui/card";
import {
	Form,
	FormControl,
	FormField,
	FormItem,
	FormLabel,
	FormMessage,
} from "@/components/ui/form";
import { Input } from "@/components/ui/input";
import { useAuth } from "@/providers/AuthProvider";

const loginSchema = z.object({
	email: z.string().email().nonempty(),
	password: z.string().min(5),
});

export const LoginForm = () => {
	const { authOptions, login } = useAuth();
	const { state } = useLocation();
	const isDevelopment =
		import.meta.env.DEV && import.meta.env.MODE === "development";
	const form = useForm({
		defaultValues: {
			email: isDevelopment ? (import.meta.env.VITE_DEV_LOGIN_EMAIL ?? "") : "",
			password: isDevelopment
				? (import.meta.env.VITE_DEV_LOGIN_PASSWORD ?? "")
				: "",
		},
		resolver: zodResolver(loginSchema),
	});

	const handleLogin = async (values: z.infer<typeof loginSchema>) => {
		try {
			await login(values.email, values.password);
		} catch {
			form.setError("email", { message: "Login failed" });
		}
	};

	return (
		<Card className="mx-auto max-w-md">
			<CardHeader>
				<CardTitle className="text-2xl">Login</CardTitle>
				<CardDescription>
					Enter your credentials to access your account.
				</CardDescription>
			</CardHeader>
			<CardContent>
				{state?.passwordReset === true && (
					<p className="mb-4 text-sm" role="status">
						Password updated. Sign in with your new password.
					</p>
				)}
				<Form {...form}>
					<form className="space-y-6" onSubmit={form.handleSubmit(handleLogin)}>
						<FormField
							control={form.control}
							name="email"
							render={({ field }) => (
								<FormItem>
									<FormLabel>Email</FormLabel>
									<FormControl>
										<Input {...field} placeholder="example@email.com" />
									</FormControl>
									<FormMessage />
								</FormItem>
							)}
						/>
						<FormField
							control={form.control}
							name="password"
							render={({ field }) => (
								<FormItem>
									<div className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1">
										<FormLabel>Password</FormLabel>
										{authOptions.passwordReset && (
											<Link
												className="text-sm underline underline-offset-4"
												to="/forgot-password"
											>
												Forgot your password?
											</Link>
										)}
									</div>
									<FormControl>
										<Input {...field} placeholder="********" type="password" />
									</FormControl>
									<FormMessage />
								</FormItem>
							)}
						/>
						<Button className="w-full" type="submit">
							Login
						</Button>
					</form>
				</Form>
				<GitHubSignInButton />
				<div className="mt-4 text-center text-sm">
					Don&apos;t have an account?{" "}
					<Link className="underline" to="/register">
						Sign up
					</Link>
				</div>
			</CardContent>
		</Card>
	);
};
