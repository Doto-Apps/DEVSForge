import { Loader2 } from "lucide-react";
import { useParams } from "react-router-dom";
import { WebAppDashboard } from "@/components/custom/webapp/WebAppDashboard";
import NavHeader from "@/components/nav/nav-header";
import { useGetWebAppDeploymentById } from "@/queries/webapp/useGetWebAppDeploymentById";

export function WebAppDeployment() {
	const { deploymentId } = useParams<{ deploymentId: string }>();
	const { data: deployment, isLoading } = useGetWebAppDeploymentById(
		deploymentId ? { params: { path: { id: deploymentId } } } : null,
	);

	if (isLoading) {
		return (
			<div className="flex h-screen items-center justify-center">
				<Loader2
					aria-label="Loading deployment"
					className="size-8 animate-spin"
				/>
			</div>
		);
	}
	if (!deployment?.contract || !deployment.modelId)
		return <p className="p-6">Deployment not found.</p>;

	return (
		<div className="flex h-screen min-w-0 w-full flex-col">
			<NavHeader
				breadcrumbs={[
					{ href: "/", label: "Home" },
					{ href: "/webapps", label: "WebApps" },
					{ label: deployment.name || "Deployment" },
				]}
				showModeToggle
				showNavActions={false}
			/>
			<div className="min-h-0 flex-1 overflow-auto">
				<WebAppDashboard
					contract={deployment.contract}
					description={deployment.description}
					key={deploymentId}
					modelId={deployment.modelId}
					name={deployment.name || "WebApp"}
					schema={deployment.uiSchema}
					visibility={deployment.isPublic ? "Public" : "Private"}
				/>
			</div>
		</div>
	);
}
