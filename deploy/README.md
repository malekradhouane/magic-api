# Déploiement de MAGIC

Chaque dépôt publie son image dans GHCR après un push sur `main`. Les pull requests construisent l’image pour vérification. Le Compose de production utilise `magic-api:main`, `magic-front:main` et `magic-admin:main` dans le namespace du propriétaire GitHub. Les tags `sha-<SHA court>` permettent de sélectionner une révision par service.

Sur le serveur, placer `compose.yaml` et `.env.prod` dans le même dossier. Créer le fichier privé à partir de `.env.prod.example`, avec des secrets aléatoires distincts et les URL HTTPS publiques. Pour des images privées, connecter Docker à ghcr.io avec un compte disposant de la lecture des packages. Pour une installation existante, vérifier le nom du volume PostgreSQL attaché avant le premier démarrage et le renseigner dans `POSTGRES_VOLUME`. Le projet historique du dossier deploy utilise normalement `deploy_postgres_data`. Faire une sauvegarde vérifiée avant les migrations.

Depuis ce dossier, mettre à jour les services avec les images publiées :

```sh
docker compose --env-file .env.prod -f compose.yaml pull
docker compose --env-file .env.prod -f compose.yaml up -d --no-build
docker compose --env-file .env.prod -f compose.yaml ps
```

Le proxy HTTPS de l’hôte relaie l’API vers 127.0.0.1:5002, la boutique vers 127.0.0.1:8080 et le back-office vers 127.0.0.1:8081. Adapter les noms DNS et certificats dans Nginx. Le réseau Compose fixe par défaut la passerelle à 172.30.24.1. Si le sous-réseau est déjà utilisé, adapter MAGIC_DOCKER_SUBNET, MAGIC_DOCKER_GATEWAY et TRUSTED_PROXIES ensemble. Pour une installation existante, arrêter l'ancien Compose et recréer le réseau avec `docker compose --env-file .env.prod -f compose.yaml down` avant la première mise à jour, en conservant les volumes. Utiliser uniquement l’adresse du proxy vue par l’API dans `TRUSTED_PROXIES`. La commande `docker inspect magic-api --format '{{range .NetworkSettings.Networks}}{{.Gateway}}{{end}}'` donne la passerelle à vérifier. Le proxy doit remplacer l’en-tête X-Forwarded-For avec l’adresse client validée. Les scripts de pare-feu et de sauvegarde sont dans `scripts/`. Tester le ping de l’API et l’ouverture des deux interfaces après la mise à jour.

Pour un retour à une version compatible avec le schéma de base courant, régler `API_IMAGE_TAG`, `FRONT_IMAGE_TAG` ou `ADMIN_IMAGE_TAG` sur le tag SHA publié, puis répéter les deux commandes. PostgreSQL conserve son volume. En développement, `make local` démarre uniquement les dépendances locales.

La migration 015 impose une reconnexion des utilisateurs. La migration 016 ajoute la clé de déduplication des commandes. La migration 017 invalide les anciens liens d'activation et de récupération. La migration 018 initialise le seuil historique de livraison gratuite à 150 TND. La migration 019 introduit le délai d'expiration des commandes et l'unicité des liens de validation. La déconnexion invalide toutes les sessions du même compte. Les identifiants externes doivent être uniques par fournisseur avant la migration 015.

Les commandes réservent le stock à leur création. Dans le back-office, Paramètres > Commandes permet de régler le délai de confirmation (15 jours par défaut). Au démarrage, puis toutes les heures, l'API annule les commandes encore en attente au-delà du délai et libère leur stock et leur quota de promotion. Le délai s'applique aussi aux commandes existantes. Vérifier les commandes en attente avant la première mise en production. Une commande déjà payée nécessite un traitement de remboursement par le personnel.

Les anciens liens de suivi par téléphone sont désactivés. Le client connecté retrouve ses commandes dans son compte. Pour un invité, le prochain courriel d’expédition inclut un lien signé valable 30 jours.

Avant la bascule, vérifier les deux identifiants R2 et la clé OpenAI signalés dans l’audit chez leurs fournisseurs, révoquer les anciens secrets et examiner l’activité. Contrôler aussi les journaux antérieurs de l’API, du proxy et des migrations. Toute rotation de la clé de signature invalide également les liens de suivi signés.

## Étape 1 — Créer le VPS Hetzner
1. Hetzner Cloud → **New Server**.
2. Image : **Ubuntu 24.04**. Type : **CX22** (2 vCPU / 4 Go). Localisation :
   Nuremberg ou Falkenstein (bonne latence vers la Tunisie via le CDN).
3. Ajoute ta **clé SSH** (génère-la en local si besoin :
   `ssh-keygen -t ed25519 -C "toi@host"`).
4. (Optionnel +~1 €/mois mais recommandé client sérieux) active les **Backups**.
5. Crée le serveur, note son **IP publique**.

## Étape 2 — Sécuriser le serveur
En local, connecte-toi : `ssh root@<IP>`. Puis copie les scripts sur le serveur
(ou clone le repo). Édite `deploy/scripts/01-server-setup.sh` :
- `NEW_USER` (ex. `magic`)
- `SSH_PUBKEY` = ta clé **publique** (`cat ~/.ssh/id_ed25519.pub`)

Lance :
```bash
sudo bash deploy/scripts/01-server-setup.sh
```
Ça crée l'utilisateur, durcit SSH (clé only), active UFW + fail2ban + updates
auto, et installe Docker.

**Important** : ouvre un NOUVEAU terminal et vérifie
`ssh magic@<IP>` AVANT de fermer la session root.

## Étape 3 — DNS Cloudflare pour l'API
Dans Cloudflare → DNS → ajoute :
- `A` `api` → `<IP du VPS>` — **Proxy activé (orange cloud)**.

SSL/TLS → mode **Full (strict)**.

## Étape 4 — Nginx + HTTPS sur le VPS
```bash
sudo apt-get install -y nginx certbot python3-certbot-nginx
sudo cp ~/MAGIC/deploy/nginx/magic-api.conf /etc/nginx/sites-available/
# remplace api.votredomaine.tn par ton vrai sous-domaine dans le fichier
sudo nano /etc/nginx/sites-available/magic-api.conf
sudo ln -s /etc/nginx/sites-available/magic-api.conf /etc/nginx/sites-enabled/
sudo rm -f /etc/nginx/sites-enabled/default
sudo mkdir -p /var/www/certbot
sudo nginx -t && sudo systemctl reload nginx
sudo certbot --nginx -d api.votredomaine.tn   # certificat d'origine
```
Teste : `curl https://api.votredomaine.tn/ping`.

## Étape 5 — Verrouiller 80/443 sur Cloudflare uniquement
Une fois que l'API répond via Cloudflare :
```bash
sudo bash ~/MAGIC/deploy/scripts/02-firewall-cloudflare.sh
sudo ufw status numbered
```
Désormais, seul le trafic Cloudflare atteint le serveur.

## Étape 6 — Stockage images : Cloudflare R2
1. Cloudflare → R2 → crée le bucket `magic-products`.
2. Crée un **API Token R2** (Access Key / Secret).
3. Connecte un domaine public au bucket → `cdn.votredomaine.tn`.
4. Reporte les valeurs dans `.env.prod` (`R2_*` + `R2_PUBLIC_BASE_URL`) puis
   `docker compose --env-file .env.prod -f compose.yaml up -d --no-build` pour recharger l'API.

## Étape 7 — Sauvegardes automatiques
```bash
chmod +x ~/MAGIC/deploy/scripts/backup-db.sh
crontab -e
# Ajoute :
30 3 * * * /home/magic/MAGIC/deploy/scripts/backup-db.sh >> /home/magic/backups/backup.log 2>&1
```
Garde 14 jours de dumps. Restauration :
```bash
gunzip -c ~/backups/magicdb-XXXX.sql.gz | \
  docker exec -i magic-postgres psql -U <POSTGRES_USER> -d <POSTGRES_DB>
```

---

## Connexion Google et Facebook

Enregistrer les URL de retour HTTPS du domaine API auprès de chaque fournisseur, au chemin `/api/auth/google/callback` ou `/api/auth/facebook/callback`. Renseigner les mêmes URL dans `.env.prod`, ainsi que `FRONTEND_URL`, puis recréer le service API. Conserver la clé de session OAuth entre les redémarrages.
