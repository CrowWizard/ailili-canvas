-- Replace db_password when running the script; do not write the password here.
CREATE USER infinite_canvas WITH LOGIN PASSWORD :'db_password';
CREATE DATABASE infinite_canvas OWNER infinite_canvas;
