# Public docs

The user guides [nsgo.dev](https://github.com/nsgo-dev/nsgo-website) publishes at <https://nsgo.dev/onegit/docs/> from `main`, for people using Onegit and for developers embedding its Git view. How Onegit works inside stays in [ARCHITECTURE.md](../../ARCHITECTURE.md).

- `en/` and `zh/` hold the same pages, sections and code blocks. Rewrite English first, then translate.
- Each page's front matter gives its `title`, `description`, sidebar `group` in the page's language, and `order`. `index.md` is the docs home.
- Link between pages with relative `.md` links, such as `settings.md#where-data-lives`; other relative links go to GitHub. Images live in `images/`.
- Quote UI labels as the app shows them in that language, and state only what the code does.
