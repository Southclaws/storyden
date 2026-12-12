import flatten from "lodash/fp/flatten";
import groupBy from "lodash/fp/groupBy";
import keyBy from "lodash/fp/keyBy";
import values from "lodash/fp/values";

import {
  AccountAuthMethod,
  AccountAuthMethodList,
  AuthProvider,
  AuthProviderList,
} from "@/api/openapi-schema";

import { filterWithLink } from "./oauth";

const groupProviders = keyBy<AuthProvider>("provider");

export function groupAuthProviders(providers: AuthProviderList) {
  const { password, webauthn: _webauthn, ...rest } = groupProviders(providers);

  const oauth = filterWithLink(values(rest));

  return {
    password: Boolean(password),
    oauth,
  };
}

const groupMethods = groupBy((v: AccountAuthMethod) => v.provider.provider);

export function groupAuthMethods(methods: AccountAuthMethodList) {
  const { password, webauthn: _webauthn, ...rest } = groupMethods(methods);

  return {
    password: password,
    methods: flatten(values(rest)),
  };
}
