export interface CursorPage<T = unknown> {
  items: T[];
  next?: string;
}

type PageItem<P extends CursorPage> = P["items"][number];

const maximumPageRequests = 2_048;
const maximumRowsPerPage = 1_000;
const maximumCollectedRows = 100_000;
const maximumRetainedCursorCodeUnits = 1_024 * 1_024;

class PaginationError extends Error {
  constructor(detail: string) {
    super(`pagination ${detail}`);
    this.name = "PaginationError";
  }
}

function capacityError(capacity: string, limit: number, observed: number): PaginationError {
  return new PaginationError(`${capacity} capacity exceeded: ${observed} > ${limit}`);
}

export interface AutoPagingPromise<P extends CursorPage>
  extends Promise<P>, AsyncIterable<PageItem<P>> {
  pages(): AsyncIterable<P>;
  autoPagingToArray(): Promise<PageItem<P>[]>;
  autoPagingEach(
    visitor: (item: PageItem<P>) => void | boolean | Promise<void | boolean>,
  ): Promise<void>;
}

export function createAutoPagingPromise<P extends CursorPage>(
  fetchPage: (cursor?: string) => Promise<P>,
  initialCursor?: string,
): AutoPagingPromise<P> {
  const readPage = async (cursor?: string): Promise<P> => {
    const page = await fetchPage(cursor);
    if (page.items.length > maximumRowsPerPage) {
      throw capacityError("page row", maximumRowsPerPage, page.items.length);
    }
    return page;
  };

  // The promise hands the first page to the caller before iteration may start.
  let firstNext: string | undefined;
  const firstPage = readPage(initialCursor).then((page) => {
    firstNext = page.next;
    return page;
  });

  async function* pages(): AsyncIterableIterator<P> {
    const seen = new Set<string>();
    let retained = 0;
    if (initialCursor) {
      seen.add(initialCursor);
      retained = initialCursor.length;
    }
    let page = await firstPage;
    let next = firstNext;
    for (let requests = 1; ; requests++) {
      if (next && seen.has(next)) {
        throw new PaginationError("cursor did not advance");
      }
      yield page;
      if (!next) return;
      if (requests >= maximumPageRequests) {
        throw capacityError("page request", maximumPageRequests, requests + 1);
      }
      retained += next.length;
      if (retained > maximumRetainedCursorCodeUnits) {
        throw capacityError("retained cursor", maximumRetainedCursorCodeUnits, retained);
      }
      seen.add(next);
      page = await readPage(next);
      next = page.next;
    }
  }

  const items = async function* (): AsyncIterableIterator<PageItem<P>> {
    for await (const page of pages()) {
      yield* page.items as PageItem<P>[];
    }
  };

  const autoPagingToArray = async (): Promise<PageItem<P>[]> => {
    const result: PageItem<P>[] = [];
    for await (const page of pages()) {
      if (result.length > maximumCollectedRows - page.items.length) {
        throw capacityError(
          "collection row",
          maximumCollectedRows,
          result.length + page.items.length,
        );
      }
      result.push(...(page.items as PageItem<P>[]));
    }
    return result;
  };

  const autoPagingEach = async (
    visitor: (item: PageItem<P>) => void | boolean | Promise<void | boolean>,
  ): Promise<void> => {
    for await (const item of items()) {
      if ((await visitor(item)) === false) return;
    }
  };

  return Object.assign(firstPage, {
    pages,
    autoPagingToArray,
    autoPagingEach,
    [Symbol.asyncIterator]: items,
  });
}
