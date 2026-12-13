import type { DefaultSession } from "next-auth";

declare module "next-auth" {
  interface Session {
    error?: "PasskeySessionError" | "GitHubSessionError" | "OAuthSessionError";
    user: DefaultSession["user"] & {
      id: string;
    };
  }

  interface User {
    accessToken?: string;
    refreshToken?: string;
    expiresIn?: number;
  }
}

declare module "next-auth/jwt" {
  interface JWT {
    accessToken?: string;
    refreshToken?: string;
    expiresIn?: number;
    impersonatorUuid?: string;
    /** "Beni hatırla" choice of the sign-in. */
    remember?: boolean;
    /** Not-remembered sign-in: value of its session-only marker cookie. */
    sessionMarker?: string;
    error?: "PasskeySessionError" | "GitHubSessionError" | "OAuthSessionError";
  }
}

export {};
