# Services locaux

Depuis la racine de magic-api, copier .env.example vers .env, renseigner les identifiants puis lancer `make local`. PostgreSQL et MinIO utilisent le profil local du fichier deploy/compose.yaml. `make local-down` conserve les volumes.
