const apiBase = document.querySelector('meta[name="paperfind-api-base"]')
  ?.content.trim() || window.location.origin;

export function apiURL(path) {
  return new URL(path, apiBase);
}

export async function searchArticles({
  query,
  from = null,
  to = null,
  sortBy = 'relevance',
  signal,
}) {
  const url = apiURL('/api/search');
  url.searchParams.set('q', query);
  url.searchParams.set('sortBy', sortBy);
  if (from !== null) url.searchParams.set('from', from);
  if (to !== null) url.searchParams.set('to', to);

  const response = await fetch(url, {
    signal,
    headers: { Accept: 'application/json' },
  });
  if (!response.ok) throw new Error('Search service unavailable');
  return response.json();
}
