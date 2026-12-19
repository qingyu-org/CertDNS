import { type DnsLine } from "@/domain/dns";

export interface LineTreeNode {
  key: string;
  value: string;
  title: string;
  children?: LineTreeNode[];
}

/**
 * Converts the flat provider line list into a tree. Missing or cyclic parent
 * references are treated as roots so unexpected provider data never breaks the
 * selector.
 */
export const buildLineTree = (lines: DnsLine[]): LineTreeNode[] => {
  interface LineEntry {
    id: string;
    title: string;
    parent: string;
    node: LineTreeNode;
  }

  const entries: LineEntry[] = [];
  const byId = new Map<string, LineEntry>();
  for (const line of lines) {
    const id = (line.id ?? "").trim();
    if (!id || byId.has(id)) continue;
    const parent = (line.parent ?? "").trim();
    const entry: LineEntry = {
      id,
      title: (line.name ?? "").trim() || id,
      parent: parent && parent !== id ? parent : "",
      node: { key: id, value: id, title: (line.name ?? "").trim() || id },
    };
    entries.push(entry);
    byId.set(id, entry);
  }

  // Break parent cycles by promoting the first entry of each cycle to a root.
  for (const entry of entries) {
    const seen = new Set<string>([entry.id]);
    let current = entry.parent;
    while (current) {
      if (seen.has(current)) {
        entry.parent = "";
        break;
      }
      seen.add(current);
      const parentEntry = byId.get(current);
      if (!parentEntry) {
        entry.parent = "";
        break;
      }
      current = parentEntry.parent;
    }
  }

  const roots: LineTreeNode[] = [];
  for (const entry of entries) {
    const parentEntry = entry.parent ? byId.get(entry.parent) : undefined;
    if (parentEntry && parentEntry.id !== entry.id) {
      parentEntry.node.children ??= [];
      parentEntry.node.children.push(entry.node);
    } else {
      roots.push(entry.node);
    }
  }
  return roots;
};
