-- #1035: masaüstünden web'e tek giriş.
--
-- parent_session_uuid: web oturumunu açan masaüstü oturumu. Masaüstünden
-- çıkılınca, o oturum iptal edilince ya da parola değişince ondan doğan web
-- oturumu da geçmez. Web'den çıkmak masaüstü oturumunu bitirmez.
ALTER TABLE refresh_tokens ADD COLUMN parent_session_uuid UUID;
