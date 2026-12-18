# Documentation

Project documentation lives in `/docs` and is written in [Markdown](https://daringfireball.net/projects/markdown/syntax).  

For web-based access, these files are passed through a static site generator [MkDocs](https://www.mkdocs.org/),
specifically [MkDocs Material](https://squidfunk.github.io/mkdocs-material/) and served via Github Pages.

## Development

You can run a live-reloading web server in imitation of the production generator. To do so:

- Ensure that your python environment is using Python 3.14, the version the docs workflow uses, and its package manager pip.
  You can then install the required `mkdocs` executable and its dependencies using:
  ```
  python -m pip install -r requirements-mkdocs.txt
  ```
  `requirements-mkdocs.txt` pins every package. To change a version, edit `requirements-mkdocs.in` and regenerate it with the command at the top of `requirements-mkdocs.txt`.
- Run `mkdocs serve` from the project root. A convenience Make command is likewise provided as `make mkdocs-serve`.
- Open `http://localhost:8000` in a web browser.
- Write some docs!

