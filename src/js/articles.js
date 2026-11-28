import { showToast } from './utils.js';
<<<<<<< HEAD
=======
import { apiURL } from './search.js';

const publicationTypes = {
  article: 'مقاله',
  'journal-article': 'مقاله مجله',
  'proceedings-article': 'مقاله کنفرانس',
  preprint: 'پیش‌چاپ',
};
>>>>>>> master

export function createArticleCard(article) {
  const card = document.createElement('article');
  card.className = 'article-card';

  const topline = document.createElement('div');
  topline.className = 'article-topline';

  [
<<<<<<< HEAD
    ['article-year', String(article.year)],
    ['article-type', article.type],
=======
    ['article-year', article.year ?? 'سال نامشخص'],
    ['article-type', publicationTypes[article.type] || article.type || 'مقاله'],
>>>>>>> master
    ['', article.source],
  ].forEach(([className, value]) => {
    const item = document.createElement('span');

    if (className) {
      item.className = className;
    }

    item.textContent = value;
    topline.append(item);
  });

  const title = document.createElement('h2');
<<<<<<< HEAD
=======
  title.dir = 'auto';
>>>>>>> master
  title.textContent = article.title;

  const authors = document.createElement('p');
  authors.className = 'authors';
<<<<<<< HEAD
  authors.textContent = article.authors;

  const abstract = document.createElement('p');
  abstract.className = 'abstract';
  abstract.textContent = article.abstract;
=======
  authors.dir = 'auto';
  authors.textContent = article.authors || 'نام نویسندگان در منبع ثبت نشده است.';

  const abstract = document.createElement('p');
  abstract.className = 'abstract';
  abstract.dir = 'auto';
  abstract.textContent = article.abstract
    || (article.snippet ? `گزیدهٔ جست‌وجو: ${article.snippet}` : 'چکیده در دسترس نیست.');
>>>>>>> master

  const actions = document.createElement('div');
  actions.className = 'article-actions';

  const copyButton = document.createElement('button');
  copyButton.type = 'button';
  copyButton.textContent = 'کپی عنوان';
  copyButton.addEventListener('click', () => copyTitle(article.title));

<<<<<<< HEAD
  const sourceLabel = document.createElement('span');
  sourceLabel.className = 'article-source';
  sourceLabel.textContent = 'منبع نمونه';

  actions.append(copyButton, sourceLabel);
  card.append(topline, title, authors, abstract, actions);
=======
  const sourceLink = document.createElement('a');
  sourceLink.href = article.sourceUrl;
  sourceLink.target = '_blank';
  sourceLink.rel = 'noopener noreferrer';
  sourceLink.textContent = 'مشاهده منبع';

  const download = document.createElement('button');
  download.type = 'button';
  download.disabled = !article.canDownload || !article.downloadUrl;
  download.textContent = download.disabled ? 'PDF در دسترس نیست' : 'دانلود PDF';
  if (!download.disabled) {
    download.addEventListener('click', () => downloadPDF(download, article.downloadUrl));
  }

  actions.append(copyButton, sourceLink, download);
  card.append(topline, title, authors, abstract);
  if (article.doi) {
    const doi = document.createElement('p');
    doi.className = 'article-doi';
    doi.dir = 'ltr';
    doi.textContent = `DOI: ${article.doi}`;
    card.append(doi);
  }
  card.append(actions);
>>>>>>> master

  return card;
}

<<<<<<< HEAD
=======
async function downloadPDF(button, path) {
  button.disabled = true;
  button.textContent = 'در حال دریافت PDF…';
  let unavailable = false;
  try {
    const response = await fetch(apiURL(path));
    if (!response.ok) {
      unavailable = response.status === 404 || response.status === 502;
      throw new Error('PDF request failed');
    }
    const href = URL.createObjectURL(await response.blob());
    const link = document.createElement('a');
    link.href = href;
    link.download = 'paper.pdf';
    document.body.append(link);
    link.click();
    link.remove();
    window.setTimeout(() => URL.revokeObjectURL(href), 30_000);
  } catch {
    showToast(unavailable
      ? 'دریافت PDF ممکن نشد. صفحهٔ منبع را باز کن یا دوباره جست‌وجو کن.'
      : 'دریافت PDF انجام نشد. دوباره تلاش کن.');
  } finally {
    button.disabled = unavailable;
    button.textContent = unavailable ? 'PDF در دسترس نیست' : 'دانلود PDF';
  }
}

>>>>>>> master
async function copyTitle(title) {
  try {
    await navigator.clipboard.writeText(title);
    showToast('عنوان مقاله کپی شد.');
  } catch {
    showToast('امکان کپی خودکار وجود ندارد؛ عنوان را دستی انتخاب کن.');
  }
}

export function renderArticleList(container, articles) {
  container.replaceChildren(...articles.map(createArticleCard));
}
