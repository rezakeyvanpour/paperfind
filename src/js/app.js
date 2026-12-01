import { searchArticles } from './search.js';
import {
  getYearRange,
  renderActiveFilters,
  resetFilters,
} from './filters.js';
import { renderArticleList } from './articles.js';
import {
  getQueryWords,
  normalizeDigits,
  normalizeText,
  numberFormat,
  showToast,
} from './utils.js';

const elements = {
  homePage: document.querySelector('#homePage'),
  resultsPage: document.querySelector('#resultsPage'),
  homeForm: document.querySelector('#homeSearchForm'),
  resultsForm: document.querySelector('#resultsSearchForm'),
  homeQuery: document.querySelector('#homeQuery'),
  resultsQuery: document.querySelector('#resultsQuery'),
  queryHeading: document.querySelector('#queryHeading'),
  resultsTitle: document.querySelector('#resultsTitle'),
  articleList: document.querySelector('#articleList'),
  resultCount: document.querySelector('#resultCount'),
  emptyState: document.querySelector('#emptyState'),
<<<<<<< HEAD
=======
  searchNotice: document.querySelector('#searchNotice'),
  retrySearch: document.querySelector('#retrySearch'),
>>>>>>> master
  clearFromEmpty: document.querySelector('#clearFromEmpty'),
  yearFrom: document.querySelector('#yearFrom'),
  yearTo: document.querySelector('#yearTo'),
  yearRangeError: document.querySelector('#yearRangeError'),
  sortBy: document.querySelector('#sortBy'),
  activeFilters: document.querySelector('#activeFilters'),
};

const state = {
  query: '',
<<<<<<< HEAD
=======
  pending: null,
>>>>>>> master
};

function setPage(page) {
  const showResults = page === 'results';

  elements.homePage.hidden = showResults;
  elements.homePage.classList.toggle('is-active', !showResults);

  elements.resultsPage.hidden = !showResults;
  elements.resultsPage.classList.toggle('is-active', showResults);

  window.scrollTo({
    top: 0,
    behavior: 'smooth',
  });
}

<<<<<<< HEAD
function renderResults() {
=======
async function renderResults() {
>>>>>>> master
  const range = getYearRange(elements);

  if (!range) {
    return;
  }

<<<<<<< HEAD
  const articles = searchArticles({
    query: state.query,
    ...range,
    sortBy: elements.sortBy.value,
  });

  renderArticleList(elements.articleList, articles);

  elements.resultCount.textContent =
    `${numberFormat.format(articles.length)} مقاله`;

  elements.emptyState.hidden = articles.length > 0;
  elements.articleList.hidden = articles.length === 0;

  elements.clearFromEmpty.hidden =
    range.from === null && range.to === null;

  renderActiveFilters(elements.activeFilters, range);
=======
  state.pending?.abort();
  const controller = new AbortController();
  state.pending = controller;
  elements.articleList.replaceChildren();
  elements.articleList.hidden = true;
  elements.articleList.setAttribute('aria-busy', 'true');
  elements.emptyState.hidden = true;
  elements.retrySearch.hidden = true;
  elements.searchNotice.hidden = true;
  elements.resultCount.textContent = 'در حال جست‌وجو…';
  renderActiveFilters(elements.activeFilters, range);

  try {
    const { articles, count, sources } = await searchArticles({
      query: state.query,
      ...range,
      sortBy: elements.sortBy.value,
      signal: controller.signal,
    });
    if (state.pending !== controller) return;

    renderArticleList(elements.articleList, articles);
    elements.resultCount.textContent = `${numberFormat.format(count)} مقاله`;
    elements.emptyState.hidden = count > 0;
    elements.articleList.hidden = count === 0;
    elements.clearFromEmpty.hidden = range.from === null && range.to === null;

    const unavailable = sources.filter(({ status }) => status === 'unavailable');
    const disabled = sources.filter(({ status }) => status === 'disabled');
    const notices = [];
    if (unavailable.length) {
      notices.push(`منابع موقتاً در دسترس نیستند: ${unavailable.map(({ source }) => source).join('، ')}`);
    }
    if (disabled.length) {
      notices.push(`منابع فعال‌نشده: ${disabled.map(({ source }) => source).join('، ')}`);
    }
    elements.searchNotice.textContent = notices.join(' | ');
    elements.searchNotice.hidden = notices.length === 0;
  } catch {
    if (state.pending !== controller) return;
    elements.resultCount.textContent = 'جست‌وجو انجام نشد';
    elements.searchNotice.textContent = 'پاسخی از سرویس جست‌وجو دریافت نشد. دوباره تلاش کن.';
    elements.searchNotice.hidden = false;
    elements.retrySearch.hidden = false;
  } finally {
    if (state.pending === controller) {
      state.pending = null;
      elements.articleList.removeAttribute('aria-busy');
    }
  }
>>>>>>> master
}

function startSearch(value) {
  const query = normalizeText(value).slice(0, 240);

  const activeInput = elements.resultsPage.hidden
    ? elements.homeQuery
    : elements.resultsQuery;

  if (!query) {
    showToast('برای شروع، موضوع یا عنوانی وارد کن.');
    activeInput.focus();
    return;
  }

  if (getQueryWords(query).length === 0) {
    showToast('عبارت جست‌وجو باید شامل واژه‌های مشخص‌تری باشد.');
    activeInput.focus();
    return;
  }

  state.query = query;

  elements.queryHeading.textContent = query;
  elements.resultsQuery.value = query;

  resetFilters(elements);
  setPage('results');
  renderResults();

  elements.resultsTitle.focus();
}

function returnToHome(event) {
  event?.preventDefault();
<<<<<<< HEAD
=======
  state.pending?.abort();
  state.pending = null;
  elements.articleList.removeAttribute('aria-busy');
>>>>>>> master

  setPage('home');

  elements.homeQuery.value = state.query;
  elements.homeQuery.focus();
}

function handleSearchSubmit(event, input) {
  event.preventDefault();
  startSearch(input.value);
}

function handleResetFilters() {
  resetFilters(elements);
  renderResults();
}

elements.homeForm.addEventListener('submit', (event) => {
  handleSearchSubmit(event, elements.homeQuery);
});

elements.resultsForm.addEventListener('submit', (event) => {
  handleSearchSubmit(event, elements.resultsQuery);
});

document.querySelectorAll('.suggestion').forEach((button) => {
  button.addEventListener('click', () => {
    elements.homeQuery.value = button.dataset.query || '';
    startSearch(elements.homeQuery.value);
  });
});

document.querySelector('.brand').addEventListener('click', returnToHome);
document.querySelector('#backHome').addEventListener('click', returnToHome);

document
  .querySelector('#applyFilters')
  .addEventListener('click', renderResults);

document
  .querySelector('#resetFilters')
  .addEventListener('click', handleResetFilters);

document
  .querySelector('#clearFromEmpty')
  .addEventListener('click', handleResetFilters);

elements.sortBy.addEventListener('change', renderResults);
<<<<<<< HEAD
=======
elements.retrySearch.addEventListener('click', renderResults);
>>>>>>> master

[elements.yearFrom, elements.yearTo].forEach((input) => {
  input.addEventListener('input', () => {
    input.value = normalizeDigits(input.value)
      .replace(/[^0-9]/g, '')
      .slice(0, 4);

    elements.yearFrom.removeAttribute('aria-invalid');
    elements.yearTo.removeAttribute('aria-invalid');

    elements.yearRangeError.textContent = '';
    elements.yearRangeError.hidden = true;
  });

  input.addEventListener('keydown', (event) => {
    if (event.key === 'Enter') {
      event.preventDefault();
      renderResults();
    }
  });
});
