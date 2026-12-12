import { renderHook, waitFor } from "@testing-library/react";
import { NuqsTestingAdapter } from "nuqs/adapters/testing";
import type { PropsWithChildren } from "react";
import { SWRConfig } from "swr";
import { describe, expect, it, vi } from "vitest";

import { fetcher } from "@/api/client";
import type {
  Account,
  ThreadListResult,
  ThreadReference,
} from "@/api/openapi-schema";

import { type Props, useCatchupScreen } from "./useCatchupScreen";

vi.mock("@/api/client", () => ({ fetcher: vi.fn() }));

const thread = {
  id: "discussion-id",
  slug: "discussion",
  title: "A discussion to catch up on",
} as ThreadReference;

const unreadList: ThreadListResult = {
  threads: [thread],
  current_page: 1,
  page_size: 50,
  results: 1,
  total_pages: 1,
};

const emptyList: ThreadListResult = {
  threads: [],
  current_page: 1,
  page_size: 50,
  results: 0,
  total_pages: 0,
};

describe("Catch Up navigation", () => {
  it.each([
    { action: "reading a thread", initial: unreadList, updated: emptyList },
    {
      action: "marking a thread unread",
      initial: emptyList,
      updated: unreadList,
    },
  ])(
    "refreshes the list on return after $action",
    async ({ initial, updated }) => {
      const cache = new Map();

      function Wrapper({ children }: PropsWithChildren) {
        return (
          <NuqsTestingAdapter hasMemory>
            <SWRConfig
              value={{ provider: () => cache, keepPreviousData: true }}
            >
              {children}
            </SWRConfig>
          </NuqsTestingAdapter>
        );
      }

      const props: Props = {
        initialSession: { id: "reader-id" } as Account,
        initialPage: 1,
        initialView: "unread",
        initialCategory: "",
        initialCategoryList: { categories: [] },
        initialThreadList: initial,
      };

      vi.mocked(fetcher).mockResolvedValue(initial);
      const firstVisit = renderHook(() => useCatchupScreen(props), {
        wrapper: Wrapper,
      });

      await waitFor(() => {
        expect(firstVisit.result.current.isValidating).toBe(false);
        expect(firstVisit.result.current.data).toEqual(initial);
      });
      firstVisit.unmount();

      // Returning through the router can reuse the original server props and
      // SWR cache, even though the thread's read status has changed elsewhere.
      vi.mocked(fetcher).mockResolvedValue(updated);
      const returnVisit = renderHook(() => useCatchupScreen(props), {
        wrapper: Wrapper,
      });

      await waitFor(() => {
        expect(returnVisit.result.current.data).toEqual(updated);
      });
    },
  );
});
