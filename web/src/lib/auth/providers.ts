import { NextRequest } from "next/server";
import "server-only";

import { AuthProvider } from "@/api/openapi-schema";
import {
  authProviderList,
  getAuthProviderListUrl,
} from "@/api/openapi-server/auth";
import { fetcher } from "@/api/server";
import { groupAuthProviders } from "@/lib/auth/utils";

interface Providers {
  password: boolean;
  oauth: AuthProvider[];
}

export async function getProviders(): Promise<Providers> {
  const { data } = await authProviderList(
    {
      revalidate: 0,
      cache: "no-store",
    } as any /* HACK: "revalidate" is passed to next options. */,
  );

  return groupAuthProviders(data.providers);
}
