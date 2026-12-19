const plain = (text: string) => text.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase();

/** Programs whose name or file matches, the ones that start with the query first. */
export function search<T extends { id: string; name: string }>(query: string, list: T[]): T[] {
  const q = plain(query.trim());
  const rank = ({ id, name }: T) => {
    const n = plain(name);
    if (n.startsWith(q)) return 0;
    if (n.includes(` ${q}`)) return 1;
    return n.includes(q) || id.includes(q) ? 2 : 3;
  };
  return list
    .map((item) => ({ item, rank: rank(item) }))
    .filter((r) => r.rank < 3)
    .sort((a, b) => a.rank - b.rank)
    .slice(0, 30)
    .map((r) => r.item);
}
