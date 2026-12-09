import type { ELK, ElkNode } from "elkjs/lib/elk.bundled";
import { DEFAULT_NODE_SIZE } from "@/constants";
import type { ReactFlowInput } from "@/types";

let elk: ELK | undefined;
const elkOptions: NonNullable<ElkNode["layoutOptions"]> = {
	"elk.algorithm": "layered",
	"elk.hierarchyHandling": "INCLUDE_CHILDREN",
	"elk.layered.nodePlacement.strategy": "SIMPLE",
	"elk.layered.spacing.nodeNodeBetweenLayers": "100",
	"elk.radial.centerOnRoot": "true",
	"elk.spacing.nodeNode": "100",
};

// Fonction pour construire la hiérarchie des nœuds avec leurs enfants
const buildHierarchy = (nodes: ReactFlowInput["nodes"]) => {
	const nodeMap: Record<string, ElkNode> = {};
	const rootNodes: ElkNode[] = [];

	// Créer un dictionnaire de nœuds par ID
	nodes.forEach((node) => {
		nodeMap[node.id] = {
			children: [],
			height: Number(node.style?.height) || DEFAULT_NODE_SIZE,
			id: node.id,
			layoutOptions: {
				...elkOptions,
				// 40px model header + the same 16px gap as the other sides.
				"elk.padding": "[top=56,left=16,bottom=16,right=16]",
			},
			//targetPosition: isHorizontal ? 'left' : 'top',
			//sourcePosition: isHorizontal ? 'right' : 'bottom',
			width: Number(node.style?.width) || DEFAULT_NODE_SIZE,
		};
	});

	// Organiser les nœuds en hiérarchie en utilisant parentId
	nodes.forEach((node) => {
		if (node.parentId && nodeMap[node.parentId]) {
			nodeMap[node.parentId].children?.push(nodeMap[node.id]);
		} else {
			rootNodes.push(nodeMap[node.id]);
		}
	});

	return rootNodes;
};

// Fonction pour aplatir les nœuds hiérarchisés après la mise en page
const flattenNodes = (nodes: ElkNode[]) => {
	const flatList: ReactFlowInput["nodes"] = [];

	const extractNodes = (node: ElkNode) => {
		flatList.push({
			...node,
			position: { x: node.x || 0, y: node.y || 0 },
		} as (typeof flatList)[number]);
		if (node.children) {
			node.children.forEach(extractNodes);
		}
	};

	nodes.forEach(extractNodes);

	return flatList;
};

export const getLayoutedElements = async (
	nodes: ReactFlowInput["nodes"],
	edges: ReactFlowInput["edges"],
	direction = "RIGHT",
): Promise<ReactFlowInput> => {
	// Construire la hiérarchie de graphes avec les nœuds et leurs enfants
	const graph: ElkNode = {
		children: buildHierarchy(nodes),
		edges: edges.map((edge) => ({
			id: edge.id,
			sources: [edge.source],
			targets: [edge.target],
		})),
		id: "root",
		layoutOptions: { ...elkOptions, "elk.direction": direction },
	};

	// Générer la mise en page avec ELK
	if (!elk) {
		const { default: Elk } = await import("elkjs/lib/elk.bundled");
		elk ??= new Elk();
	}
	const layoutedGraph = await elk.layout(graph);

	// Aplatir les nœuds hiérarchisés après la mise en page
	const layoutedFlatNodes = flattenNodes(layoutedGraph.children || []);

	// Remettre à jour les données des nœuds en incluant leurs positions
	return {
		edges,
		nodes: layoutedFlatNodes
			.map<(typeof layoutedFlatNodes)[number] | undefined>((node) => {
				const nodeInNodes = nodes.find((n) => n.id === node.id);
				if (nodeInNodes) {
					return {
						...nodeInNodes,
						height: node.height,
						measured: {
							height: node.height,
							width: node.width,
						},
						position: node.position,
						width: node.width,
					};
				}

				return undefined;
			})
			.filter((node): node is (typeof layoutedFlatNodes)[number] => !!node),
	};
};
